#!/bin/sh
# Produce the exact same offline inputs locally or in CI. No private host files.
set -eu
version=${1:?expected version such as v2.18.0}
export COPYFILE_DISABLE=1
if [ "$version" = dev ]; then
  out=${HOPAXIS_DEV_DIST:-bin/hopaxis-cn}
  tag=hopaxis:dev
  archive=hopaxis-dev-linux.tar.gz
  opkg=2.18.0~dev-1
else
  printf '%s\n' "$version" | grep -Eq '^v2\.[0-9]+\.[0-9]+$' || exit 2
  out=dist
  tag="ghcr.io/loong1996/hopaxis:${version#v}"
  archive=hopaxis-offline-linux.tar.gz
  opkg="${version#v}-1"
  grep -Fq "$tag" compose.yaml
  grep -Fq "HOPAXIS_VERSION:-$version" install.sh
fi
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$out" "$work/empty"
if [ -n "$(ls -A "$out")" ]; then echo 'Output directory must be empty' >&2; exit 2; fi
cp -R licenses "$work/"
dockerfile=deploy/docker/Dockerfile.release
# Offline integration builds may reuse the exact public root bundle shipped
# in the pinned v2.2.0 image. Never import the builder's local trust store.
if [ -n "${HOPAXIS_VERIFIED_CA:-}" ]; then
  [ "$version" = dev ] || { echo "Offline CA input is dev-only" >&2; exit 1; }
  cp "$HOPAXIS_VERIFIED_CA" "$work/ca-certificates.crt"
  python3 -B - "$dockerfile" "$work" <<'PY'
from pathlib import Path
import hashlib, sys
source, out = map(Path, sys.argv[1:])
if hashlib.sha256((out/"ca-certificates.crt").read_bytes()).hexdigest() != "e9c7b63ee2623386e9b0a3ee32f499d01a8ea23dc83b8383ddff9f8e749543b7":
    raise SystemExit("Unexpected public root bundle")
lines = source.read_text().splitlines()
copy = "COPY --from=trust /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/"
tr = [line for line in lines if line.startswith("FROM --platform=") and line.endswith(" AS trust")]
if len(tr)!=1 or lines.count(copy)!=1:
    raise SystemExit("Review changes to the release Dockerfile first")
lines.remove(tr[0])
lines[lines.index(copy)] = "COPY ca-certificates.crt /etc/ssl/certs/"
(out/"Dockerfile.offline").write_text("\n".join(lines)+"\n")
PY
  dockerfile="$work/Dockerfile.offline"
fi
cp install.sh deploy/docker/load-image.sh scripts/fetch-drivers.sh scripts/hopaxis-manage.sh scripts/hopaxis-manage-linux.py scripts/join-node.sh scripts/setup-bbr.sh scripts/setup-updates.sh scripts/install-panel-docker.sh deploy/systemd/hopaxis-*.service "$out/"
if [ "$version" = dev ]; then
  sed -E 's@ghcr.io/loong1996/hopaxis:[0-9.]+@hopaxis:dev@; s/^name: hopaxis$/name: hopaxis-dev/' compose.yaml > "$out/compose.yaml"
  cp docs/try-dev.md "$out/TRY.md"
else
  cp compose.yaml "$out/"
  cp docs/releases/"$version".md "$work/notes.md"
fi
python3 -B scripts/openwrt.py --version "$opkg" --out "$work/packages" \
  --arch amd64=x86_64 --arch arm64=aarch64_generic --arch armv7=arm_cortex-a9_vfpv3-d16
cp "$work/packages/"*.ipk "$out/"
# Archive the exact same verified catalog used by the administration UI.
sh scripts/build_market_offline.sh "$out"
# Publish each pinned helper separately as well as in a matching offline bundle.
if [ "${HOPAXIS_PACKAGE_LITE:-0}" = 1 ]; then
  python3 -B scripts/package_lite.py --version "$version" --out "$out"
fi
if [ "${HOPAXIS_PACKAGE_DOCS:-0}" = 1 ]; then
  python3 -B scripts/build_handbook.py --version "$version" --out "$work/site" --zip "$out/HopAxis-docs.zip"
  rm -r "$work/site"
fi
# The independent companion has its own license, executable and buildable source.
# Normal source and offline builds never fetch upstream code implicitly.
wg_asset=hopaxis-forwardxwg-linux.tar.gz
if [ -n "${HOPAXIS_FXWG_INPUT:-}" ]; then
  python3 -B scripts/package_forwardxwg.py --input "$HOPAXIS_FXWG_INPUT" --out "$out"
elif [ "${HOPAXIS_PACKAGE_FORWARDXWG:-0}" = 1 ]; then
  python3 -B scripts/package_forwardxwg.py --download --out "$out"
fi
if [ -n "${HOPAXIS_VERIFIED_MOBILE:-}" ]; then
  for asset in HopAxis-unsigned.apk HopAxis-unsigned.ipa HopAxis-android.apk HopAxis-debug.apk; do
    if [ "$version" != dev ] && [ "$asset" = HopAxis-debug.apk ]; then continue; fi
    if [ -f "$HOPAXIS_VERIFIED_MOBILE/$asset" ]; then cp "$HOPAXIS_VERIFIED_MOBILE/$asset" "$out/"; fi
  done
fi
# The same release manifest authenticates the small driver bundles. Keep
# the two upstream notices with the binaries on every distribution path.
printf '%s\n' '{"realm":"2.9.6","gost":"3.3.3"}' > "$out/hopaxis-drivers.json"
for arch in amd64 arm64 armv7; do
  mkdir "$work/$arch"
  if [ -n "${HOPAXIS_VERIFIED_DRIVERS:-}" ]; then
    for file in realm gost LICENSE.realm LICENSE.gost; do
      cp "$HOPAXIS_VERIFIED_DRIVERS/fetch-$arch/$file" "$work/$arch/"
    done
  else
    sh scripts/fetch-drivers.sh "$arch" "$work/$arch"
  fi
  tar -czf "$out/hopaxis-drivers-linux-$arch.tar.gz" -C "$work/$arch" realm gost LICENSE.realm LICENSE.gost
  cp "bin/hopaxis-linux-$arch" "$out/hopaxis-linux-$arch"
  cp "bin/hopaxis-claim-linux-$arch" "$out/hopaxis-claim-linux-$arch"
  cp "bin/hopaxis-archive-linux-$arch" "$out/hopaxis-archive-linux-$arch"
  cp "$out/hopaxis-linux-$arch" "$work/$arch/hopaxis"
  if [ "${HOPAXIS_PACKAGE_NODE_TOOLS:-0}" = 1 ]; then
    set -- --arch "$arch" --version "$version" --out "$out" --directory "$work/$arch/hopaxis-runtime"
    if [ -n "${HOPAXIS_NGINX_EXPORTS:-}" ]; then set -- "$@" --images "$HOPAXIS_NGINX_EXPORTS"; fi
    python3 -B scripts/package_node_tools.py "$@"
  fi
  # Docker exports include their repository tag so Compose can run offline.
  platform=linux/$arch
  if [ "$arch" = armv7 ]; then platform=linux/arm/v7; fi
  docker buildx build --platform "$platform" --provenance=false \
    --build-arg "VERSION=$version" --tag "$tag" --file "$dockerfile" \
    --output "type=docker,dest=$work/$arch.tar" "$work"
  gzip -1 -c "$work/$arch.tar" >"$out/hopaxis-docker-linux-$arch.tar.gz"
  rm "$work/$arch.tar"
done
mkdir -p "$work/archive/hopaxis"
bundle="$work/archive/hopaxis"
cp -R "$work/licenses" "$out/HopAxis-market.zip" "$out/HopAxis-market.tgz" "$out/"*.service "$out/"hopaxis-linux-* "$out/"hopaxis-claim-linux-* "$out/"hopaxis-archive-linux-* install.sh scripts/fetch-drivers.sh scripts/hopaxis-manage.sh scripts/hopaxis-manage-linux.py scripts/join-node.sh scripts/setup-bbr.sh scripts/setup-updates.sh scripts/install-panel-docker.sh README.md README.zh-CN.md docs "$out/compose.yaml" sdk plugins modules themes "$bundle/"
if [ -s "$out/$wg_asset" ]; then cp "$out/$wg_asset" "$bundle/"; else wg_asset=; fi
runtime_files=
if [ "${HOPAXIS_PACKAGE_NODE_TOOLS:-0}" = 1 ]; then
    cp "$out/"hopaxis-tools-linux-*.tar.gz "$bundle/"
    runtime_files='hopaxis-tools-linux-*.tar.gz'
fi
mkdir -p "$bundle/scripts" "$bundle/integrations/forwardxwg"
cp scripts/build-forwardxwg.sh scripts/package_forwardxwg.py scripts/package_live2d.py scripts/live2d_bridge.js "$bundle/scripts/"
cp integrations/forwardxwg/adapter.go.in "$bundle/integrations/forwardxwg/"
cp go.mod go.sum "$bundle/"
mkdir -p "$bundle/internal/plugins" "$bundle/internal/geodata"
cp -R internal/plugins/catalog "$bundle/internal/plugins/"
cp internal/geodata/README.md internal/geodata/labels.json "$bundle/internal/geodata/"
cp scripts/build_geodata.py scripts/build_province_map.py scripts/build_map_labels.py "$bundle/scripts/"
find "$bundle/sdk" -type d \( -name __pycache__ -o -name node_modules \) -prune -exec rm -rf '{}' ';'
for arch in amd64 arm64 armv7; do
  mkdir -p "$bundle/drivers/$arch"
  cp "$work/$arch/realm" "$work/$arch/gost" "$work/$arch/"LICENSE.* "$bundle/drivers/$arch/"
done
(cd "$bundle" && if command -v sha256sum >/dev/null; then
  sha256sum *.service *.sh hopaxis-manage-linux.py HopAxis-market.zip HopAxis-market.tgz ${wg_asset:+"$wg_asset"} internal/geodata/labels.json hopaxis-linux-* hopaxis-claim-linux-* hopaxis-archive-linux-* $runtime_files drivers/*/* scripts/* integrations/forwardxwg/* internal/plugins/catalog/*.json go.mod go.sum > SHA256SUMS
else
  shasum -a 256 *.service *.sh hopaxis-manage-linux.py HopAxis-market.zip HopAxis-market.tgz ${wg_asset:+"$wg_asset"} internal/geodata/labels.json hopaxis-linux-* hopaxis-claim-linux-* hopaxis-archive-linux-* $runtime_files drivers/*/* scripts/* integrations/forwardxwg/* internal/plugins/catalog/*.json go.mod go.sum > SHA256SUMS
fi)
tar -czf "$out/$archive" -C "$work/archive" hopaxis
python3 - "$out" <<'PY'
from pathlib import Path
import hashlib, sys, zipfile
dest=Path(sys.argv[1])
with zipfile.ZipFile(dest/'hopaxis-sdk.zip','w',zipfile.ZIP_DEFLATED) as output:
    for item in [Path('docs/api.md'),*sorted(Path('sdk').rglob('*'))]:
        if item.is_file() and not any(s.startswith('.') or s in ('node_modules','__pycache__') for s in item.parts):
            output.write(item)
def sha256(p):
    h=hashlib.sha256()
    with p.open('rb') as f:
        for block in iter(lambda:f.read(2**20),b''): h.update(block)
    return h.hexdigest()
(dest/'SHA256SUMS').write_text(''.join(f'{sha256(p)}  {p.name}\n' for p in sorted(dest.iterdir()) if p.is_file()))
PY
if [ "$version" != dev ]; then cp "$work/notes.md" "$out/notes.md"; fi
