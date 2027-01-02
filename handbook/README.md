# HopAxis 在线与离线手册

[中文指南](https://loong1996.github.io/HopAxis/) · [English](https://loong1996.github.io/HopAxis/en/) · [下载与在线版同步的离线手册](https://loong1996.github.io/HopAxis/HopAxis-handbook.zip) · [正式版归档](https://github.com/Loong1996/HopAxis/releases/latest/download/HopAxis-docs.zip)

在线版和离线版均使用 HopAxis 默认经典主题，沿用控制台的蓝色「飞燕成川」标志和明暗配色。离线包解压后打开 `HopAxis-docs/index.html` 或 `HopAxis-docs/en/index.html`。站内图片、章节、搜索、深浅模式均可离线使用。链接到项目源码和外部站点时才需要联网。搜索支持文件名、章节标题和环境变量，按 Ctrl + K、⌘ + K 或 / 打开。匹配章节内标题时可直接跳到小节。参考手册支持按文件名和标题筛选，手机可展开本页目录，截图可点开查看。

## 维护手册

中文与英文入门文档分别在 `zh/` 和 `en/`。两个语言的章节名和顺序由 `scripts/build_handbook.py` 中的 `CHAPTERS` 控制。参考手册从 `docs/` 顶层 Markdown 自动生成，保留原语言。正文不执行嵌入的 HTML，不加载外部图片和第三方字体。截图使用 v2.18.1 默认的经典主题。中英文线路页来自同一组本机测试节点，示例名称与端口均为临时值。控制台已切换 React 构建，手册仍由本地 Python、CSS 和 JavaScript 生成，无需安装面板的前端依赖。

在项目根目录用 Python 3.10 或以上版本构建。先选新输出目录。构建过程检查内部页面、图片和锚点，生成的 ZIP 包与静态目录逐文件一致。

```sh
work=$(mktemp -d)
python3 -m venv "$work/env"
"$work/env/bin/python" -m pip install --only-binary=:all: --require-hashes -r handbook/requirements.txt
"$work/env/bin/python" scripts/build_handbook.py --version v2.18.1 --out "$work/site" --zip "$work/HopAxis-docs.zip"
```

在安装了 Playwright、Chromium 和 WebKit 的环境中运行 `python3 -B scripts/test_handbook.py "$work/site"`。测试只访问临时回环服务和本地文件。

## 发布

稳定版工作流将 `HopAxis-docs.zip` 列入 `SHA256SUMS`。正式发布成功后，`Publish HopAxis handbook` 下载最近稳定版手册，核对资产和归档清单，再把同一份静态内容部署到仓库的 GitHub Pages。若需重试，可从主分支手动运行该工作流。自行部署时解压同一份手册即可，子目录部署应保留末尾斜杠。

在发布新版本前更新站点，可在 `main` 手动运行同一工作流，选择 `source=main`。预览版会标注主分支，安装脚本指向最近稳定版。构建时将同一套页面和本地资源打包为站点的 `HopAxis-handbook.zip`，供 README 和手册下载。正式发布成功后，站点和下载包会同步切换到已校验的正式版手册。手动选择 `source=release` 可以随时恢复正式版。
