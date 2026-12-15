# 无人机模拟器 · Wails 3 桌面构建

需要 Go 1.26 及以上、Wails CLI 3.0.0 和 Bun。Vite 8 使用 Node.js 时，建议采用 Node.js 22.12 及以上的 LTS 版本。在项目根目录执行以下命令。

| 命令 | 效果 |
| --- | --- |
| `wails3 dev` | 开发模式，Vite 默认使用 `127.0.0.1:9245`。端口占用时可用 `wails3 dev -port 9246`。 |
| `wails3 task common:generate:bindings` | 更新 `frontend/bindings/` 中的 TypeScript 类、方法和事件类型。 |
| `wails3 build` | 生成当前系统的桌面程序，输出到 `bin/`。 |
| `wails3 package` | 构建并打包当前系统的应用。 |
| `wails3 task darwin:universal` | 在 macOS 上生成同时支持 Apple 芯片和 Intel 的应用与 `bin/无人机模拟器-macOS-Universal.zip`。 |

构建会根据 `frontend/bun.lock` 安装依赖、生成绑定、检查 TypeScript 并打包前端，最后将 `frontend/dist/` 嵌入 Go 程序。更新 Go 接口时，请一并提交生成的绑定。直接执行 `go test ./...` 前，应先运行一次 `wails3 build`，或在 `frontend/` 运行 `bun install --frozen-lockfile` 和 `bun run build`。

## 各平台

- **macOS** 需要 Xcode Command Line Tools。正式包为 `bin/无人机模拟器.app`，开发包为 `bin/dev/无人机模拟器.app`。两者在程序坞中均显示为「无人机模拟器」，分别沿用各自的应用标识，使用本地临时签名。对外分发需另行完成开发者签名与公证。
- **Windows** 的可执行文件为 `bin/无人机模拟器.exe`。生成安装程序需安装 NSIS 并确保 `makensis` 位于 PATH 中。在 macOS 上也可执行 `wails3 package GOOS=windows GOARCH=amd64`，生成 `bin/无人机模拟器-Windows-x64-安装版.exe`。升级时默认使用已登记的安装目录和卸载记录。
- **Linux** 在目标系统构建，需 C 编译器、pkg-config、GTK 4 与 WebKitGTK 6.0 的开发文件。Debian 和 Ubuntu 上的软件包名称为 `libgtk-4-dev` 和 `libwebkitgtk-6.0-dev`。命令名为 `drone-simulator`，输出为 `bin/drone-simulator.deb`。

应用图标源文件是 `frontend/src/assets/brand.svg`。更新图标时，将其导出成 1024 × 1024 的 `build/appicon.png`，再执行 `wails3 generate icons -input build/appicon.png -macfilename bin/icons.icns -windowsfilename build/windows/icon.ico`。

开发监视规则在 `build/config.yml`，构建步骤在根目录 `Taskfile.yml`。版本号和应用标识保存在各平台的打包文件中，发布时需同步更新。
