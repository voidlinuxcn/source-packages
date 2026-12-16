# Void Linux CN 源码软件包

每个源包使用一个 `pkg-<pkgbase>` 仓库。GitHub Pages 提供包目录和静态 JSON 索引。受限软件包由用户自己的机器构建。公开二进制软件源继续由 [void-packages](https://github.com/voidlinuxcn/void-packages) 管理。

- [Linux QQ 配方](https://github.com/voidlinuxcn/pkg-linuxqq)
- [Google Chrome 官方配方](https://github.com/void-linux/void-packages/tree/master/srcpkgs/google-chrome)

目录也索引 Void 官方源码树中声明 `restricted=yes` 的配方，例如 Chrome、Discord 和 Spotify。官方配方直接在索引指定的官方提交上构建。

## vcn

配置 Void Linux CN 二进制源后，用 `sudo xbps-install -S vcn` 安装和更新。也可以从 [目录站](https://voidlinuxcn.github.io/source-packages/#vcn) 下载对应架构的独立 Go 程序，放在 `~/.local/bin/vcn`。本地构建需要 Void Linux 和官方 `xbps-src` 所要求的命名空间支持。第一次构建会初始化缓存中的官方构建树。

`vcn qq` 混搜 XBPS 二进制仓库和源码目录，并提供编号选择。`vcn search qq` 为只读混搜。搜索结果里 `[*]` 表示该版本已安装，`[-]` 表示未安装。`community` 和 `restricted` 分别是社区配方和 Void 官方受限配方。源码配方后面的 `!` 表示本机架构不在配方声明的范围内。用户仍可选择该配方，确认后用 `xbps-src -b` 尝试本地构建。二进制搜索使用 XBPS 为当前架构加载的索引。

二进制仓库名优先取 XBPS 实际加载的配置文件名，例如 `20-voidlinuxcn.conf` 显示为 `voidlinuxcn`。通用文件名或缺少配置名称时，用签名者或仓库地址。重名后缀由地址生成，仓库色由名称稳定计算。`NO_COLOR=1`、`TERM=dumb` 或重定向时使用纯文本。

```sh
vcn qq
vcn search qq
vcn query -s qq          # 已安装，XBPS 原生查询
vcn query -Rs qq         # 二进制仓库，XBPS 原生查询
vcn show linuxqq        # 包或配方详情
vcn build linuxqq
vcn install linuxqq
vcn install -n gcc make
vcn install --source google-chrome
vcn install --repository URL niri
vcn install -Su
vcn remove NAME
```

交互搜索支持空格、逗号和范围多选，例如 `1 3-5`，直接回车取消。显式安装包名时，对同名二进制候选按 XBPS 版本规则选新版并提示版本差异。最高版本并列时，交互终端可以选择仓库，非交互按 XBPS 配置顺序使用第一个。指定 `-R` 或 `--repository` 时使用 XBPS 原生仓库选择。整机更新先交给 XBPS，再处理由 vcn 安装并记录的源码包。

源码构建前会显示配方、文件清单和固定 Git 提交。构建使用普通用户，安装由 XBPS 执行。`-n` 或 `--dry-run` 只显示计划。`vcn sync` 刷新源码目录，`vcn install -S` 同步 XBPS 仓库。源码目录刷新失败时，混搜仍能显示 XBPS 结果。

### 切换社区源镜像

`vcn` 支持通过配置文件或环境变量切换社区配方索引源（按优先级从高到低生效：`VCN_MIRROR` > `~/.config/vcn/config` > `/etc/vcn.conf`）：

```ini
# ~/.config/vcn/config 或 /etc/vcn.conf
mirror = gitlab
```

可选值：`github`（GitHub Pages + GitHub 社区仓库）、`gitlab`（GitLab Pages + `gitlab.com/voidlinuxcn/pkg-*`）或自定义 `https://...` 索引地址。不同镜像使用独立的本地缓存文件，切换后无需手动清缓存。

## 收录配方

每个仓库保留 `srcpkgs/<pkgbase>/template` 和完整的配方文件。在 `repositories.txt` 加入包名。CI 从经过审核的配方分支生成索引，记录版本、架构、仓库地址和提交号，并定时刷新。索引生成只读取模板元数据。第一版收录单输出、依赖可从 Void 软件源取得的配方。

本机可运行 `./generate-index` 生成 `dist/`。用 `VCN_INDEX_FILE` 指向生成的 JSON 可在部署之前测试 helper。

## GitLab 镜像

[GitLab Pages](https://voidlinuxcn.gitlab.io/source-packages/) 提供同一份网页和索引，从该站下载的 vcn 默认读取 GitLab 索引。列入 `repositories.txt` 的社区配方在 GitLab 下使用同名的 `pkg-*` 项目，索引保留原提交号。新增配方时，先在 GitLab 创建同名公开项目并启用镜像部署密钥的写权限。Void 官方配方继续指向上游仓库。

GitHub Actions 在每次索引部署时同步配方并生成静态文件。GitLab Pages 项目的 CI 配置见 `gitlab/pages.gitlab-ci.yml`。它只接收项目专用 Runner 上的上传任务，该 Runner 在同一个 GitHub Actions 作业内运行。
