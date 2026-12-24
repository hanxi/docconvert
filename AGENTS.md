# docconvert 开发指南

- 根目录提供转换与 PDF 处理 API，`photopdf/` 负责图片转 PDF，`internal/` 存放内部实现。`cmd/wasm/` 复用同一套 Go API，`cmd/docconvert/` 是随版本发布的命令行工具，只调用公开 API，不内嵌字体。
- 使用 Go 1.26.1 或更新版本。改动用 `gofmt` 格式化，运行 `go test ./...` 并用 `GOOS=js GOARCH=wasm go build -o /dev/null ./cmd/wasm` 验证 WASM 构建。
- 转换、排版或 PDF 处理有变化时，在 cups-web 用同一提交运行 `make test-docconvert-parity`。`cmd/check-parity/` 通过参数接收 worker 和资源。独立构建与测试应能在本仓库运行。
- 命令行工具用 `-tags minimal_fonts` 构建，转换时取 `-font` 指定的字体或系统里的 TrueType 中文字体（`.ttf`/`.ttc`，CFF 字体不支持）。改动后运行 `go test -tags minimal_fonts ./cmd/docconvert`。推送 `v*` 标签会触发 `.github/workflows/release.yml`，用 `scripts/release.sh` 为各平台打包并发布到 Release。
- 回归样本放在 `testdata/`。新增第三方样本或字体时提交来源和许可证。README 与专题文档同步更新中英文版。