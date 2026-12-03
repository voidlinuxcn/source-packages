"use strict";

const search = document.querySelector("#search");
const results = document.querySelector("#packages");
const status = document.querySelector("#status");
let packages = [];

function element(tag, text) {
  const node = document.createElement(tag);
  node.textContent = text;
  return node;
}

function link(text, href) {
  const anchor = element("a", text);
  anchor.href = href;
  return anchor;
}

function archLabel(arch) {
  if (/^(x86_64|i686|aarch64|armv[567]l|ppc64|ppc64le|ppc|riscv64)$/.test(arch)) return arch + " (glibc)";
  return arch;
}

function card(pkg) {
  const article = element("article", "");
  article.id = pkg.name;
  const label = pkg.provider === "official" ? "Void 官方 · 本地构建" : "社区 · 本地构建";
  article.append(element("h2", pkg.name), element("p", pkg.description));
  const metadata = element("p", [pkg.version, pkg.arch.map(archLabel).join(" / ") || "默认架构规则", label].join(" · "));
  metadata.className = "meta";
  article.append(metadata);
  const browse = pkg.git.replace(/\.git$/, "");
  const tree = new URL(pkg.git).hostname === "gitlab.com" ? "/-/tree/" : "/tree/";
  const links = element("div", "");
  links.className = "links";
  links.append(link("查看配方", browse + tree + pkg.commit + "/srcpkgs/" + pkg.pkgbase));
  if (pkg.provider === "community") links.append(link("Git 仓库", browse));
  article.append(links);
  const details = element("details", "");
  details.append(element("summary", "手动构建"));
  const commands = [
    "git clone https://github.com/void-linux/void-packages.git",
    "git -C void-packages checkout " + pkg.upstream
  ];
  if (pkg.provider === "community") {
    const directory = "pkg-" + pkg.pkgbase;
    commands.push("git clone " + pkg.git, "git -C " + directory + " checkout " + pkg.commit,
      "cp -a " + directory + "/srcpkgs/" + pkg.pkgbase + " void-packages/srcpkgs/");
  }
  const binpkgs = pkg.repository ? "hostdir/binpkgs/" + pkg.repository : "hostdir/binpkgs";
  commands.push("cd void-packages",
    "printf '%s\\n' XBPS_ALLOW_RESTRICTED=yes >> etc/conf",
    "./xbps-src pkg " + pkg.pkgbase,
    'sudo xbps-install -R "$PWD/' + binpkgs + '" ' + pkg.name);
  const pre = element("pre", "");
  pre.append(element("code", commands.join("\n")));
  details.append(pre);
  article.append(details);
  return article;
}

function render() {
  const term = search.value.trim().toLowerCase();
  const matching = packages.filter(pkg => (pkg.name + " " + pkg.description).toLowerCase().includes(term));
  status.textContent = matching.length ? matching.length + " 个配方" : "没有匹配的配方";
  results.replaceChildren(...matching.map(card));
}

fetch("./api/v1/packages.json").then(response => {
  if (!response.ok) throw new Error("HTTP " + response.status);
  return response.json();
}).then(index => {
  packages = index.packages.map(pkg => ({...pkg, upstream: index.upstream}));
  search.addEventListener("input", render);
  render();
  if (location.hash) document.getElementById(location.hash.slice(1))?.scrollIntoView();
}).catch(() => { status.textContent = "索引读取失败，请稍后刷新。"; });
