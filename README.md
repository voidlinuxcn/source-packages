# Void Linux CN 源码软件包

每个源包使用一个 `pkg-<pkgbase>` 仓库。GitHub Pages 提供包目录和静态 JSON 索引。受限软件包由用户自己的机器构建。公开二进制软件源继续由 [void-packages](https://github.com/voidlinuxcn/void-packages) 管理。

- [Linux QQ 配方](https://github.com/voidlinuxcn/pkg-linuxqq)
- [Google Chrome 官方配方](https://github.com/void-linux/void-packages/tree/master/srcpkgs/google-chrome)

目录也索引 Void 官方源码树中声明 `restricted=yes` 的配方，例如 Chrome、Discord 和 Spotify。官方配方直接在索引指定的官方提交上构建。

## vcn

从 [目录站](https://voidlinuxcn.github.io/source-packages/#vcn) 下载对应架构的独立 Go 程序，可安装到 `~/.local/bin/vcn`。本地构建需要 Void Linux、`git`、`bash`、可用的 XBPS 命令和官方 `xbps-src` 所要求的命名空间支持。第一次使用会检出并初始化缓存中的官方构建树。

vcn 可执行文件对同一 CPU 架构的 glibc 和 musl 通用。搜索、查看和构建时读取 `xbps-uhelper arch`，按 Void 的 `archs` 模式（包括 `*-musl` 和排除项）检查配方。当前 Linux QQ 和官方 Google Chrome 配方只支持 glibc 的 x86_64 与 aarch64。

搜索结果按 `[-] 仓库/包名-版本 描述` 排列。`[*]` 表示该版本已安装，`[-]` 表示未安装。`community` 来自社区配方，`restricted` 来自 Void 官方受限配方。配方行末尾显示架构兼容性。颜色由仓库名自动决定，同一仓库在不同搜索里颜色一致。`NO_COLOR=1`、`TERM=dumb` 或重定向输出时使用纯文本。

二进制仓库以 XBPS 实际加载的地址为准。显示名称优先取对应的配置文件名，例如 `20-my-repo.conf` 显示为 `my-repo`。没有可用文件名时使用签名者，最后用地址生成短名。重名附加由地址计算的后缀。安装时把实际地址传给 XBPS。

```sh
vcn qq
vcn query -Rs qq
vcn query -R linuxqq
vcn build linuxqq
vcn install linuxqq
vcn install --source google-chrome
vcn install -Su
```

`vcn qq` 列出编号，可用空格、逗号和范围多选，例如 `1 3-5`。直接回车取消。二进制包使用所选仓库和版本，源码包仍需确认配方后才构建。

`vcn install` 优先使用 XBPS 已配置的仓库。源码构建前会显示配方、文件清单和固定 Git 提交。构建使用普通用户，安装由 `sudo xbps-install` 执行。`vcn install -Su` 先更新系统的 XBPS 软件包，然后更新由 vcn 安装并记录的源码包。配方更新应递增 version 或 revision。

## 收录配方

每个仓库保留 `srcpkgs/<pkgbase>/template` 和完整的配方文件。在 `repositories.txt` 加入包名。CI 从经过审核的配方分支生成索引，记录版本、架构、仓库地址和提交号，并定时刷新。索引生成只读取模板元数据。第一版收录单输出、依赖可从 Void 软件源取得的配方。

本机可运行 `./generate-index` 生成 `dist/`。用 `VCN_INDEX_FILE` 指向生成的 JSON 可在部署之前测试 helper。

## GitLab 镜像

[GitLab Pages](https://voidlinuxcn.gitlab.io/source-packages/) 提供同一份网页和索引，从该站下载的 vcn 默认读取 GitLab 索引。列入 `repositories.txt` 的社区配方在 GitLab 下使用同名的 `pkg-*` 项目，索引保留原提交号。新增配方时，先在 GitLab 创建同名公开项目并启用镜像部署密钥的写权限。Void 官方配方继续指向上游仓库。

GitHub Actions 在每次索引部署时同步配方并生成静态文件。GitLab Pages 项目的 CI 配置见 `gitlab/pages.gitlab-ci.yml`。它只接收项目专用 Runner 上的上传任务，该 Runner 在同一个 GitHub Actions 作业内运行。
