# docconvert 开发指南

简体中文 · [English](AGENTS.en.md)

## 项目结构

- 根目录提供文档转换和 PDF 处理 API。图片转 PDF 的通用逻辑位于 `photopdf/`。
- `internal/` 包含旧版 Office 解析、绘图和 PDF 字符映射等内部实现。
- `cmd/wasm/` 是浏览器入口，调用同一套 Go API。`cmd/check-parity/` 用于对照原生 Go 和浏览器 worker 的输出。
- `testdata/` 包含回归样本、字体和来源说明。新增第三方样本或字体时，将来源和许可证一起提交。

## 开发与验证

- 使用 Go 1.26.1 或更新版本，提交前用 `gofmt` 格式化改动的 Go 文件。
- 运行 `go test ./...`，并用 `GOOS=js GOARCH=wasm go build -o docconvert.wasm ./cmd/wasm` 验证浏览器构建。
- 转换、排版或 PDF 处理有变化时，在 [cups-web](https://github.com/hanxi/cups-web) 使用同一提交运行 `make test-docconvert-parity`，验证实际 worker 和原生 Go 输出。
- 独立的测试与构建应能从本仓库运行。集成测试所需的前端 worker 和资源通过 `check-parity` 参数传入。
- 更新 README 或开发指南时，同步维护中英文版本。
