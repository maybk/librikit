#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 2 ] || [ "$#" -gt 4 ]; then
  echo "Usage: $0 <version> <sha256sums-file> [output-dir] [release-date]" >&2
  exit 1
fi

version="${1#v}"
sums_file="$2"
out_dir="${3:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
release_date="${4:-}"

if [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "Version must match MAJOR.MINOR.PATCH: $version" >&2
  exit 1
fi

if [ -n "$release_date" ] && [[ ! "$release_date" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]]; then
  echo "Release date must match YYYY-MM-DD: $release_date" >&2
  exit 1
fi

if [ ! -f "$sums_file" ]; then
  echo "SHA256SUMS file does not exist: $sums_file" >&2
  exit 1
fi

extract_sum() {
  local asset="$1"
  local sum
  sum="$(
    awk -v target="$asset" '
      NF >= 2 {
        file = $2
        sub(/^\*/, "", file)
        if (file == target) {
          print tolower($1)
          exit
        }
      }
    ' "$sums_file"
  )"
  if [[ ! "$sum" =~ ^[0-9a-f]{64}$ ]]; then
    echo "Missing or invalid SHA-256 for $asset in $sums_file" >&2
    exit 1
  fi
  printf '%s' "$sum"
}

extract_optional_sum() {
  local asset="$1"
  awk -v target="$asset" '
    NF >= 2 {
      file = $2
      sub(/^\*/, "", file)
      if (file == target) {
        print tolower($1)
        exit
      }
    }
  ' "$sums_file"
}

macos_arm64_sha="$(extract_sum "librikit-${version}-macos-arm64.dmg")"
macos_amd64_sha="$(extract_sum "librikit-${version}-macos-amd64.dmg")"
linux_arm64_sha="$(extract_sum "librikit-${version}-linux-arm64.tar.gz")"
linux_amd64_sha="$(extract_sum "librikit-${version}-linux-amd64.tar.gz")"
windows_amd64_sha="$(extract_sum "librikit-${version}-windows-amd64.zip")"
windows_arm64_sha="$(extract_sum "librikit-${version}-windows-arm64.zip")"
windows_amd64_setup_sha="$(extract_optional_sum "librikit-${version}-windows-amd64-setup.exe")"
windows_arm64_setup_sha="$(extract_optional_sum "librikit-${version}-windows-arm64-setup.exe")"

mkdir -p "$out_dir/Casks" "$out_dir/bucket"

cat > "$out_dir/Casks/librikit.rb" <<EOF
cask "librikit" do
  arch arm: "arm64", intel: "amd64"

  version "${version}"
  sha256 arm:          "${macos_arm64_sha}",
         intel:        "${macos_amd64_sha}",
         arm64_linux:  "${linux_arm64_sha}",
         x86_64_linux: "${linux_amd64_sha}"

  on_macos do
    url "https://github.com/maybk/librikit/releases/download/v#{version}/librikit-#{version}-macos-#{arch}.dmg"

    depends_on macos: :ventura

    app "LibriKit.app"

    postflight_steps do
      run "/usr/bin/xattr",
          args:           ["-rd", "com.apple.quarantine", "{{appdir}}/LibriKit.app"],
          writable_paths: ["LibriKit.app"],
          writable_base:  :appdir
    end

    uninstall quit: "com.librikit.app"

    zap trash: [
          "~/.librikit",
          "~/Library/Application Support/com.librikit.app",
          "~/Library/Caches/com.librikit.app",
          "~/Library/Preferences/com.librikit.app.plist",
          "~/Library/Saved Application State/com.librikit.app.savedState",
        ]
  end
  on_linux do
    url "https://github.com/maybk/librikit/releases/download/v#{version}/librikit-#{version}-linux-#{arch}.tar.gz"

    binary "librikit"

    zap trash: "~/.librikit"
  end

  name "LibriKit"
  desc "Desktop workbench for books and long-form text"
  homepage "https://github.com/maybk/librikit"

  livecheck do
    url :url
    strategy :github_latest
  end

  auto_updates true
end
EOF

jq --indent 4 -n \
  --arg version "$version" \
  --arg amd64_sha "$windows_amd64_sha" \
  --arg arm64_sha "$windows_arm64_sha" \
  '{
    version: $version,
    description: "Desktop workbench for books and long-form text",
    homepage: "https://github.com/maybk/librikit",
    license: "MIT",
    architecture: {
      "64bit": {
        url: ("https://github.com/maybk/librikit/releases/download/v" + $version + "/librikit-" + $version + "-windows-amd64.zip"),
        hash: $amd64_sha
      },
      "arm64": {
        url: ("https://github.com/maybk/librikit/releases/download/v" + $version + "/librikit-" + $version + "-windows-arm64.zip"),
        hash: $arm64_sha
      }
    },
    pre_uninstall: [
      "Get-Process -Name '\''librikit'\'' -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue"
    ],
    shortcuts: [
      [
        "librikit.exe",
        "LibriKit"
      ]
    ],
    checkver: "github",
    autoupdate: {
      architecture: {
        "64bit": {
          url: "https://github.com/maybk/librikit/releases/download/v$version/librikit-$version-windows-amd64.zip"
        },
        "arm64": {
          url: "https://github.com/maybk/librikit/releases/download/v$version/librikit-$version-windows-arm64.zip"
        }
      },
      hash: {
        url: "$baseurl/SHA256SUMS.txt"
      }
    }
  }' > "$out_dir/bucket/librikit.json"

if [[ "$windows_amd64_setup_sha" =~ ^[0-9a-f]{64}$ ]] && [[ "$windows_arm64_setup_sha" =~ ^[0-9a-f]{64}$ ]]; then
  winget_schema_ver="1.28.0"
  winget_dir="$out_dir/winget/manifests/m/maybk/LibriKit/${version}"
  mkdir -p "$winget_dir"
  amd64_upper="$(printf '%s' "$windows_amd64_setup_sha" | tr '[:lower:]' '[:upper:]')"
  arm64_upper="$(printf '%s' "$windows_arm64_setup_sha" | tr '[:lower:]' '[:upper:]')"

  cat > "$winget_dir/maybk.LibriKit.yaml" <<EOF
# yaml-language-server: \$schema=https://aka.ms/winget-manifest.version.${winget_schema_ver}.schema.json

PackageIdentifier: maybk.LibriKit
PackageVersion: ${version}
DefaultLocale: en-US
ManifestType: version
ManifestVersion: ${winget_schema_ver}
EOF

  {
    cat <<EOF
# yaml-language-server: \$schema=https://aka.ms/winget-manifest.installer.${winget_schema_ver}.schema.json

PackageIdentifier: maybk.LibriKit
PackageVersion: ${version}
InstallerType: nullsoft
Scope: machine
UpgradeBehavior: install
ProductCode: maybkLibriKit
ElevationRequirement: elevatesSelf
EOF
    if [ -n "$release_date" ]; then
      printf 'ReleaseDate: %s\n' "$release_date"
    fi
    cat <<EOF
InstallationMetadata:
  DefaultInstallLocation: '%ProgramFiles%\maybk\LibriKit'
Installers:
- Architecture: x64
  InstallerUrl: https://github.com/maybk/librikit/releases/download/v${version}/librikit-${version}-windows-amd64-setup.exe
  InstallerSha256: ${amd64_upper}
- Architecture: arm64
  InstallerUrl: https://github.com/maybk/librikit/releases/download/v${version}/librikit-${version}-windows-arm64-setup.exe
  InstallerSha256: ${arm64_upper}
ManifestType: installer
ManifestVersion: ${winget_schema_ver}
EOF
  } > "$winget_dir/maybk.LibriKit.installer.yaml"

  cat > "$winget_dir/maybk.LibriKit.locale.en-US.yaml" <<EOF
# yaml-language-server: \$schema=https://aka.ms/winget-manifest.defaultLocale.${winget_schema_ver}.schema.json

PackageIdentifier: maybk.LibriKit
PackageVersion: ${version}
PackageLocale: en-US
Publisher: maybk
PublisherUrl: https://github.com/maybk
PublisherSupportUrl: https://github.com/maybk/librikit/issues
PackageName: LibriKit
PackageUrl: https://github.com/maybk/librikit
License: MIT
LicenseUrl: https://github.com/maybk/librikit/blob/HEAD/LICENSE
ShortDescription: Desktop workbench for books and long-form text
Tags:
- book
- chapter
- ebook
- markdown
- novel
- text-processing
- text-splitter
- txt
ReleaseNotesUrl: https://github.com/maybk/librikit/releases/tag/v${version}
ManifestType: defaultLocale
ManifestVersion: ${winget_schema_ver}
EOF

  cat > "$winget_dir/maybk.LibriKit.locale.zh-CN.yaml" <<EOF
# yaml-language-server: \$schema=https://aka.ms/winget-manifest.locale.${winget_schema_ver}.schema.json

PackageIdentifier: maybk.LibriKit
PackageVersion: ${version}
PackageLocale: zh-CN
PackageName: LibriKit
ShortDescription: 面向书籍与长篇文本的桌面工作台
Tags:
- markdown
- txt
- 电子书
- 书籍
- 章节
- 长文本
- 小说
- 文本处理
ManifestType: locale
ManifestVersion: ${winget_schema_ver}
EOF
fi
