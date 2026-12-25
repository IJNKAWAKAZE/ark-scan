# 镜像里只放编译好的程序。数据、页面、配置都从外面挂进来，
# 所以改触发词或页面不用重新做镜像，重启容器就行。
FROM alpine:3.21
WORKDIR /app
COPY ark-scan /app/ark-scan
EXPOSE 8080
ENTRYPOINT ["/app/ark-scan", "-config", "/app/config.yaml", "serve"]
