package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const recognizePrompt = `你在帮一个"拍东西收集图鉴"的小游戏识别照片。

下面是词表。看照片的主体是什么，只能从词表里选，并且原样返回词表里的写法。

规则：
- 主体是指拍照的人明显想拍的东西，一般在画面中间、占的地方最大。
- 只返回主体。背景里的、角落里的、垫在下面的东西都不算，不要拿它们凑数。
- 主体在词表里找不到对应的词，就返回空列表。
- 主体既有具体的词又有宽泛的词时，两个都返回，具体的排前面。例如照片是一只黑猫，返回"黑猫"和"猫"。
- 画面里有几样东西同样显眼时，可以都返回，最显眼的排前面。
- 画出来的、屏幕上显示的、做成玩具或雕像的，也算。
- 拿不准的不要返回。

只输出 JSON，格式是 {"words": ["词1", "词2"]}，不要输出别的内容。

词表：
%s`

// recognize 把照片发给模型，返回照片的主体对应词表中的哪些词，最显眼的排在最前面。
// image 是图片文件的原始内容，mimeType 例如 "image/jpeg"。
func recognize(ctx context.Context, cfg ModelConfig, words []string, image []byte, mimeType string) ([]string, error) {
	imageURL := "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(image)

	request := map[string]any{
		"model": cfg.Name,
		"messages": []any{
			map[string]any{
				"role": "user",
				"content": []any{
					map[string]any{
						"type": "text",
						"text": fmt.Sprintf(recognizePrompt, strings.Join(words, "、")),
					},
					map[string]any{
						"type": "image_url",
						// detail 设成 low：认物体不需要看清细节，这样又快又省钱
						"image_url": map[string]any{"url": imageURL, "detail": "low"},
					},
				},
			},
		},
	}
	if cfg.JSONSchema {
		request["response_format"] = wordsSchema(words)
	}

	reply, err := chatCompletion(ctx, cfg, request)
	if err != nil {
		return nil, err
	}

	var result struct {
		Words []string `json:"words"`
	}
	if err := json.Unmarshal([]byte(extractJSON(reply)), &result); err != nil {
		return nil, fmt.Errorf("模型返回的不是预期的 JSON: %s", reply)
	}

	// 不管模型怎么答，只留词表里真有的词，顺便去重
	valid := map[string]bool{}
	for _, word := range words {
		valid[word] = true
	}
	var hits []string
	for _, word := range result.Words {
		if valid[word] {
			hits = append(hits, word)
			valid[word] = false
		}
	}
	return hits, nil
}

// wordsSchema 生成结构化输出的约束：words 数组里只能出现词表里的词。
func wordsSchema(words []string) map[string]any {
	return map[string]any{
		"type": "json_schema",
		"json_schema": map[string]any{
			"name":   "scan_result",
			"strict": true,
			"schema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"words": map[string]any{
						"type":  "array",
						"items": map[string]any{"type": "string", "enum": words},
					},
				},
				"required":             []string{"words"},
				"additionalProperties": false,
			},
		},
	}
}

// chatCompletion 调用 OpenAI 兼容的 chat/completions 接口，返回模型回复的文本。
func chatCompletion(ctx context.Context, cfg ModelConfig, request map[string]any) (string, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(ctx, time.Duration(cfg.TimeoutSeconds)*time.Second)
	defer cancel()

	url := strings.TrimRight(cfg.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求模型失败: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("模型接口返回 %d: %s", resp.StatusCode, respBody)
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", fmt.Errorf("解析模型接口的响应: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("模型接口没有返回内容: %s", respBody)
	}
	return parsed.Choices[0].Message.Content, nil
}

// extractJSON 取出回复里的 JSON 部分。
// 没开结构化输出时，有的模型会在 JSON 外面包一层 ```json 或者多说两句话。
func extractJSON(reply string) string {
	start := strings.Index(reply, "{")
	end := strings.LastIndex(reply, "}")
	if start < 0 || end < start {
		return reply
	}
	return reply[start : end+1]
}
