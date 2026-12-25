package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	_ "time/tzdata" // 服务器上没装时区数据时也能用 Asia/Shanghai
)

// 照片最大 5MB，小程序上传前会先压缩，正常远小于这个数
const maxPhotoBytes = 5 << 20

// 每日次数按北京时间的零点重置
var beijing = mustLoadLocation("Asia/Shanghai")

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

func today() string {
	return time.Now().In(beijing).Format("2006-01-02")
}

type Server struct {
	cfg   *Config
	dex   *Dex
	words []string
	store *Store
}

func serve(cfg *Config, dex *Dex) error {
	if cfg.Telegram.BotToken == "" && cfg.Telegram.DevUserID == 0 {
		return errors.New("配置里没填 telegram.bot_token")
	}
	if cfg.Telegram.DevUserID != 0 {
		log.Printf("注意: 开着 telegram.dev_user_id，不验证玩家身份，只能在本机调试时用")
	}

	if err := os.MkdirAll(cfg.PhotoDir, 0o755); err != nil {
		return err
	}
	store, err := openStore(cfg.DBPath)
	if err != nil {
		return err
	}
	defer store.Close()

	s := &Server{cfg: cfg, dex: dex, words: dex.Words(), store: store}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/scan", s.withPlayer(s.handleScan))
	mux.HandleFunc("GET /api/dex", s.withPlayer(s.handleDex))
	mux.HandleFunc("GET /api/profile/{id}", s.withPlayer(s.handleProfile))
	mux.Handle("GET /photos/", http.StripPrefix("/photos/", http.FileServer(http.Dir(cfg.PhotoDir))))
	mux.Handle("GET /", noCache(http.FileServer(http.Dir(cfg.WebDir))))

	log.Printf("监听 %s", cfg.Listen)
	return http.ListenAndServe(cfg.Listen, mux)
}

// noCache 让浏览器每次都来问一下页面文件有没有更新。
// 不加的话 Telegram 会一直用缓存里的旧页面，改了也看不到。
func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		next.ServeHTTP(w, r)
	})
}

// ---- 身份 ----

// withPlayer 先确认玩家身份，再调用真正的处理函数。
// 小程序每个请求都要带请求头  Authorization: tma <Telegram 的 initData>
func (s *Server) withPlayer(handle func(http.ResponseWriter, *http.Request, *Player)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		player, err := s.currentPlayer(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, err.Error())
			return
		}
		if err := s.store.SavePlayer(player); err != nil {
			serverError(w, err)
			return
		}
		handle(w, r, player)
	}
}

func (s *Server) currentPlayer(r *http.Request) (*Player, error) {
	if id := s.cfg.Telegram.DevUserID; id != 0 {
		return &Player{ID: id, Name: "调试玩家"}, nil
	}
	initData, ok := strings.CutPrefix(r.Header.Get("Authorization"), "tma ")
	if !ok {
		return nil, errors.New("请从 Telegram 里打开")
	}
	return verifyInitData(initData, s.cfg.Telegram.BotToken)
}

// ---- 扫描 ----

type scanResponse struct {
	Hit       bool      `json:"hit"`
	Words     []string  `json:"words"`     // 照片里认出来的触发词
	Operator  *Operator `json:"operator"`  // 抽到的干员，没抽到时为 null
	Word      string    `json:"word"`      // 是哪个触发词带来的
	Own       bool      `json:"own"`       // true 表示是专属触发词
	IsNew     bool      `json:"is_new"`    // 是不是第一次获得
	Remaining int       `json:"remaining"` // 今天还剩几次
	Bonus     int       `json:"bonus"`     // 赠送的次数还剩几次
}

// handleScan 收一张照片（表单字段名 photo），识别、抽干员、记进图鉴。
func (s *Server) handleScan(w http.ResponseWriter, r *http.Request, player *Player) {
	day := today()
	used, err := s.store.HitsOn(player.ID, day)
	if err != nil {
		serverError(w, err)
		return
	}
	bonus, err := s.store.Bonus(player.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	// 每天的次数先用，用完了再扣赠送的
	useBonus := used >= s.cfg.DailyScans
	if useBonus && bonus == 0 {
		writeError(w, http.StatusTooManyRequests, "今天的次数用完了，明天再来")
		return
	}

	image, mimeType, err := readPhoto(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	hits, err := recognize(r.Context(), s.cfg.Model, s.words, image, mimeType)
	if err != nil {
		log.Printf("识别失败: %v", err)
		writeError(w, http.StatusBadGateway, "识别服务出错了，稍后再试")
		return
	}

	response := scanResponse{Words: hits, Remaining: max(s.cfg.DailyScans-used, 0), Bonus: bonus}
	if response.Words == nil {
		response.Words = []string{}
	}

	got := draw(s.dex, s.cfg.StarRates, hits)
	if got == nil {
		if err := s.store.AddScan(player.ID, day, hits, ""); err != nil {
			serverError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, response)
		return
	}

	had, err := s.store.Has(player.ID, got.Operator.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	// 只有第一次获得时才留照片
	photo := ""
	if !had {
		photo, err = s.savePhoto(image, mimeType)
		if err != nil {
			serverError(w, err)
			return
		}
	}
	if err := s.store.AddOwned(player.ID, got.Operator.ID, got.Word, photo); err != nil {
		serverError(w, err)
		return
	}
	if err := s.store.AddScan(player.ID, day, hits, got.Operator.ID); err != nil {
		serverError(w, err)
		return
	}

	response.Hit = true
	response.Operator = got.Operator
	response.Word = got.Word
	response.Own = got.Own
	response.IsNew = !had
	if useBonus {
		if err := s.store.UseBonus(player.ID); err != nil {
			serverError(w, err)
			return
		}
		response.Bonus--
	} else {
		response.Remaining--
	}
	writeJSON(w, http.StatusOK, response)
}

// readPhoto 从上传的表单里取出照片。
func readPhoto(w http.ResponseWriter, r *http.Request) (image []byte, mimeType string, err error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxPhotoBytes)
	file, _, err := r.FormFile("photo")
	if err != nil {
		return nil, "", errors.New("没有收到照片，或者照片太大")
	}
	defer file.Close()

	image, err = io.ReadAll(file)
	if err != nil {
		return nil, "", errors.New("照片没传完整")
	}
	mimeType = http.DetectContentType(image)
	if photoExtension(mimeType) == "" {
		return nil, "", errors.New("只支持 jpg、png、webp 格式的照片")
	}
	return image, mimeType, nil
}

func photoExtension(mimeType string) string {
	switch mimeType {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	}
	return ""
}

// savePhoto 把照片存到 photo_dir，返回文件名。
// 文件名是随机的，知道名字才能访问，所以 /photos/ 不再另外验证身份。
func (s *Server) savePhoto(image []byte, mimeType string) (string, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	name := hex.EncodeToString(random) + photoExtension(mimeType)
	if err := os.WriteFile(filepath.Join(s.cfg.PhotoDir, name), image, 0o644); err != nil {
		return "", err
	}
	return name, nil
}

// ---- 图鉴 ----

type dexEntry struct {
	*Operator
	Owned *Owned `json:"owned"` // 没获得时为 null
}

type dexResponse struct {
	DailyScans int        `json:"daily_scans"`
	Remaining  int        `json:"remaining"`
	Bonus      int        `json:"bonus"`
	Operators  []dexEntry `json:"operators"`
}

// handleDex 返回全部干员，以及玩家拥有其中哪些。
func (s *Server) handleDex(w http.ResponseWriter, r *http.Request, player *Player) {
	owned, err := s.store.OwnedBy(player.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	used, err := s.store.HitsOn(player.ID, today())
	if err != nil {
		serverError(w, err)
		return
	}

	bonus, err := s.store.Bonus(player.ID)
	if err != nil {
		serverError(w, err)
		return
	}

	response := dexResponse{
		DailyScans: s.cfg.DailyScans,
		Remaining:  max(s.cfg.DailyScans-used, 0),
		Bonus:      bonus,
	}
	for _, op := range s.dex.Operators {
		response.Operators = append(response.Operators, dexEntry{Operator: op, Owned: owned[op.ID]})
	}
	writeJSON(w, http.StatusOK, response)
}

// ---- 档案 ----

type profileSection struct {
	Title  string `json:"title"`
	Text   string `json:"text"` // 没解锁时为空
	Locked bool   `json:"locked"`
	Need   int    `json:"need"` // 累计获得几次才解锁
}

// handleProfile 返回一个干员的档案。获得次数不够的段落只给标题，不给正文。
func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request, player *Player) {
	id := r.PathValue("id")
	owned, err := s.store.OwnedBy(player.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	mine := owned[id]
	if mine == nil {
		writeError(w, http.StatusForbidden, "还没有获得这个干员")
		return
	}

	sections := []profileSection{}
	for i, section := range s.dex.Profiles[id] {
		need := unlockCount(s.cfg.ProfileUnlock, i)
		out := profileSection{Title: section.Title, Need: need, Locked: mine.Count < need}
		if !out.Locked {
			out.Text = section.Text
		}
		sections = append(sections, out)
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": mine.Count, "sections": sections})
}

// unlockCount 返回档案第 index 段（从 0 开始）需要获得几次才解锁。
func unlockCount(rule []int, index int) int {
	if index < len(rule) {
		return rule[index]
	}
	return rule[len(rule)-1]
}

// ---- 输出 ----

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("出错: %v", err)
	writeError(w, http.StatusInternalServerError, "服务器出错了")
}
