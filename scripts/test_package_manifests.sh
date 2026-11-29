#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
render_script="$repo_root/scripts/render_package_manifests.sh"

if [ ! -f "$render_script" ]; then
  echo "missing package manifest renderer: ${render_script#"$repo_root/"}" >&2
  exit 1
fi

tmp_dir="$(mktemp -d)"
trap 'rm -rf "$tmp_dir"' EXIT

cat > "$tmp_dir/SHA256SUMS.txt" <<'EOF'
1111111111111111111111111111111111111111111111111111111111111111  librikit-1.2.3-macos-arm64.dmg
2222222222222222222222222222222222222222222222222222222222222222  librikit-1.2.3-macos-amd64.dmg
3333333333333333333333333333333333333333333333333333333333333333  librikit-1.2.3-linux-arm64.tar.gz
4444444444444444444444444444444444444444444444444444444444444444  librikit-1.2.3-linux-amd64.tar.gz
5555555555555555555555555555555555555555555555555555555555555555  librikit-1.2.3-windows-amd64.zip
6666666666666666666666666666666666666666666666666666666666666666  librikit-1.2.3-windows-arm64.zip
7777777777777777777777777777777777777777777777777777777777777777  librikit-1.2.3-windows-amd64-setup.exe
8888888888888888888888888888888888888888888888888888888888888888  librikit-1.2.3-windows-arm64-setup.exe
EOF

bash "$render_script" "v1.2.3" "$tmp_dir/SHA256SUMS.txt" "$tmp_dir" "2026-11-12"
cask_file="$tmp_dir/Casks/librikit.rb"
scoop_file="$tmp_dir/bucket/librikit.json"

for required_cask in \
  'cask "librikit" do' \
  'arch arm: "arm64", intel: "amd64"' \
  'version "1.2.3"' \
  'arm64_linux:' \
  'x86_64_linux:' \
  'on_macos do' \
  'depends_on macos: :ventura' \
  'app "LibriKit.app"' \
  'postflight_steps do' \
  'run "/usr/bin/xattr"' \
  'args:           ["-rd", "com.apple.quarantine", "{{appdir}}/LibriKit.app"]' \
  'uninstall quit: "com.librikit.app"' \
  '~/.librikit' \
  'on_linux do' \
  'binary "librikit"' \
  '1111111111111111111111111111111111111111111111111111111111111111'; do
  if ! grep -Fq -- "$required_cask" "$cask_file"; then
    echo "Rendered Cask is missing required stanza: $required_cask" >&2
    exit 1
  fi
done
if grep -Fq 'depends_on macos: ">=' "$cask_file"; then
  echo "Rendered Cask must use Homebrew 7 symbol syntax (depends_on macos: :ventura)" >&2
  exit 1
fi
if grep -Eq '(["/])librikit\.app"' "$cask_file"; then
  echo "Rendered Cask must reference LibriKit.app matching package_macos_dmg.sh, not lowercase librikit.app" >&2
  exit 1
fi

if command -v ruby >/dev/null 2>&1; then
  ruby -c "$cask_file" >/dev/null
fi

jq -e '
  .version == "1.2.3" and
  .homepage == "https://github.com/maybk/librikit" and
  .license == "MIT" and
  (.bin // null) == null and
  .checkver == "github" and
  .architecture."64bit".hash == "5555555555555555555555555555555555555555555555555555555555555555" and
  .architecture.arm64.hash == "6666666666666666666666666666666666666666666666666666666666666666" and
  .shortcuts == [["librikit.exe", "LibriKit"]] and
  ((.pre_uninstall | join("\n")) | contains("librikit")) and
  .autoupdate.hash.url == "$baseurl/SHA256SUMS.txt"
' "$scoop_file" >/dev/null
diff -u "$scoop_file" <(jq --indent 4 . "$scoop_file")

winget_out="$tmp_dir/winget/manifests/m/maybk/LibriKit/1.2.3"
for wf in \
  "$winget_out/maybk.LibriKit.yaml" \
  "$winget_out/maybk.LibriKit.installer.yaml" \
  "$winget_out/maybk.LibriKit.locale.en-US.yaml" \
  "$winget_out/maybk.LibriKit.locale.zh-CN.yaml"; do
  test -s "$wf"
  grep -Fq '.1.28.0.schema.json' "$wf"
  grep -Fq 'ManifestVersion: 1.28.0' "$wf"
  if command -v ruby >/dev/null 2>&1; then
    ruby -rpsych -rdate -e 'Psych.safe_load_file(ARGV[0], permitted_classes: [Date])' "$wf"
  fi
done
grep -Fq 'InstallerType: nullsoft' "$winget_out/maybk.LibriKit.installer.yaml"
grep -Fq 'ElevationRequirement: elevatesSelf' "$winget_out/maybk.LibriKit.installer.yaml"
grep -Fq "DefaultInstallLocation: '%ProgramFiles%\\maybk\\LibriKit'" "$winget_out/maybk.LibriKit.installer.yaml"
grep -Fq 'ReleaseDate: 2026-11-12' "$winget_out/maybk.LibriKit.installer.yaml"
grep -Fq '7777777777777777777777777777777777777777777777777777777777777777' "$winget_out/maybk.LibriKit.installer.yaml"
grep -Fq -- '- chapter' "$winget_out/maybk.LibriKit.locale.en-US.yaml"
grep -Fq -- '- 章节' "$winget_out/maybk.LibriKit.locale.zh-CN.yaml"

no_date_dir="$tmp_dir/no-date"
bash "$render_script" "v1.2.3" "$tmp_dir/SHA256SUMS.txt" "$no_date_dir"
if grep -Fq 'ReleaseDate:' "$no_date_dir/winget/manifests/m/maybk/LibriKit/1.2.3/maybk.LibriKit.installer.yaml"; then
  echo "Unexpected ReleaseDate when release-date argument is omitted" >&2
  exit 1
fi
