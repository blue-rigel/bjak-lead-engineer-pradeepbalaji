#!/usr/bin/env bash
# Offline inference after setup; never run a model or install system packages here.
set -euo pipefail
export LC_ALL=C
cd -- "$(dirname -- "$0")/.."

die() { printf 'setup: %s\n' "$*" >&2; exit 1; }
[[ $(uname -s)/$(uname -m) == Linux/x86_64 ]] || die 'Only Linux/amd64 CPU is pinned. Use an x86-64 Linux host with glibc (not Alpine/musl).'
for command in curl go jq sha256sum tar; do
    command -v "$command" >/dev/null || die "Install $command and rerun setup."
done
pin() { jq -er "$1" models.lock.json; }
lib=${YZMA_LIB:-./lib}
name=$(pin .generation.filename)
model=${GENERATION_MODEL_PATH:-./models/$name}
embedding_name=$(pin .embedding.filename)
embedding=${EMBEDDING_MODEL_PATH:-./models/$embedding_name}
mkdir -p -- "$lib" "$(dirname -- "$model")" "$(dirname -- "$embedding")" tmp bin

# Temporary downloads live on the destination filesystem, so interrupted or bad
# downloads never replace an installed file. Only remove our own staging paths.
temporary=()
trap 'if ((${#temporary[@]})); then rm -rf -- "${temporary[@]}"; fi' EXIT
matches() { [[ -f $1 ]] && [[ $(sha256sum < "$1") == "$2  -" ]]; }
fetch() {
    local url=$1 hash=$2 dest=$3 part
    if matches "$dest" "$hash"; then return; fi
    printf 'Fetching %s\n' "$dest" >&2
    part=$(mktemp -- "$dest.part.XXXXXX")
    temporary+=("$part")
    # A cached Hub redirect can contain an expired CDN signature. Ask for a
    # fresh redirect when weights are needed; the revision and hash stay fixed.
    if [[ $url == https://huggingface.co/*/resolve/*.gguf ]]; then
        url+="?download=true&nonce=$(date +%s)-${part##*.}"
    fi
    curl -fLsS --proto '=https' --proto-redir '=https' --retry 3 --connect-timeout 20 -o "$part" "$url"
    matches "$part" "$hash" || die "SHA-256 mismatch for $url; existing file not replaced."
    chmod 644 "$part"
    mv -fT -- "$part" "$dest"
}

base="https://huggingface.co/$(pin .generation.repository)/resolve/$(pin .generation.revision)"
fetch "$base/LICENSE" "$(pin .generation.license_sha256)" "$model.LICENSE"
fetch "$base/$name" "$(pin .generation.sha256)" "$model"
base="https://huggingface.co/$(pin .embedding.repository)/resolve/$(pin .embedding.revision)"
fetch "$(pin .embedding.license_url)" "$(pin .embedding.license_sha256)" "$embedding.LICENSE"
fetch "$base/$embedding_name" "$(pin .embedding.sha256)" "$embedding"

# The official archive has no per-file manifest. Pin the hash of the sorted
# sha256sum listing (including SONAME aliases) for the CPU inference subset.
native_digest() (cd -- "$1" && sha256sum LICENSE lib*.so* | sha256sum)
expected="$(pin .native.installed_manifest_sha256)  -"
if [[ $(native_digest "$lib" 2>/dev/null) != "$expected" ]]; then
    url=$(pin .native.url)
    archive="tmp/${url##*/}"
    fetch "$url" "$(pin .native.sha256)" "$archive"
    stage=$(mktemp -d -- "$lib/.setup.XXXXXX")
    temporary+=("$stage")
    tar -xzf "$archive" --strip-components=1 --no-same-owner -C "$stage" --wildcards \
        '*/LICENSE' '*/libllama.so*' '*/libggml.so*' '*/libggml-base.so*' '*/libggml-cpu-*.so'
    [[ $(native_digest "$stage") == "$expected" ]] || die "Unexpected native library layout in $archive."
    # Don't mix releases/backends or delete another installation's files.
    shopt -s nullglob
    for file in "$lib"/lib*.so*; do
        [[ -e $stage/${file##*/} ]] || die "Unexpected library $file. Set YZMA_LIB to a dedicated, empty directory."
    done
    mv -ft "$lib" -- "$stage"/*
fi

module=$(pin .yzma.module)
version=$(pin .yzma.version)
sum=$(pin .yzma.module_sum)
cli_matches() {
    [[ -x $1 ]] && go version -m -json "$1" | jq -e --arg m "$module" --arg v "$version" --arg sum "$sum" \
        '.Path == $m and .Main.Version == $v and .Main.Sum == $sum' >/dev/null
}
# Build the CLI locally from the checksum-verified module; no global GOBIN changes.
if ! cli_matches bin/yzma || ! (cd bin && sha256sum --check --status yzma.sha256 2>/dev/null); then
    stage=$(mktemp -d -- "$PWD/bin/.setup.XXXXXX")
    temporary+=("$stage")
    GOBIN="$stage" CGO_ENABLED=0 go install -trimpath "$module@$version"
    cli_matches "$stage/yzma" || die 'Built CLI does not match the pinned yzma module.'
    (cd "$stage" && sha256sum yzma > yzma.sha256)
    mv -ft bin -- "$stage/yzma" "$stage/yzma.sha256"
fi
while IFS=$'\t' read -r file url hash; do
    fetch "$url" "$hash" "bin/$file"
done < <(pin '.yzma.notices[] | [.filename,.url,.sha256] | @tsv')
printf 'Installed pinned CPU runtime in %s and verified %s and %s.\n' "$lib" "$model" "$embedding"
