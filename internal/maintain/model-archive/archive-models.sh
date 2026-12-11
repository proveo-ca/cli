#!/usr/bin/env bash
# SPEC: _spec/internal/maintain/model-archive.puml
set -euo pipefail

die() {
  printf '%s\n' "$*" >&2
  exit 1
}

usage() {
  printf 'Usage: %s {--plan | --download DIRECTORY} [--format auto|gguf|mlx] [--exclude MODEL]...\n' "${0##*/}"
}

mode=${1:-}
destination=''
case "$mode" in
  --help|-h) usage; exit 0 ;;
  --plan) shift ;;
  --download)
    [[ -n "${2:-}" && "$2" != --format ]] || die "$(usage)"
    destination=$2
    shift 2
    ;;
  *) die "$(usage)" ;;
esac
selection=auto
exclusions=()
repo_id='^[[:alnum:]_.-]+/[[:alnum:]_.-]+$'
while [[ $# -gt 0 ]]; do
  case "$1" in
    --format)
      [[ "${2:-}" =~ ^(auto|gguf|mlx)$ ]] || die "$(usage)"
      selection=$2
      ;;
    --exclude)
      [[ "${2:-}" =~ $repo_id && "$2" != -* ]] || die "$(usage)"
      exclusions+=("$2")
      ;;
    *) die "$(usage)" ;;
  esac
  shift 2
done
limit=3000000000000

for executable in curl jq; do
  command -v "$executable" >/dev/null || die "Install $executable to archive models."
done

script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
scratch=$(mktemp -d)
lock=''
cleanup() {
  if [[ -n "$lock" ]]; then
    rm -f -- "$lock/manifest.json"
    rmdir -- "$lock"
  fi
  rm -rf -- "$scratch"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

hub='https://huggingface.co'
request() {
  curl --fail --location --silent --show-error --retry 3 --connect-timeout 20 "$@"
}

while IFS=$'\t' read -r model format repo revision pattern; do
  [[ -n "$model" && "$model" != \#* ]] || continue
  [[ "$model" =~ $repo_id && "$repo" =~ $repo_id && "$revision" =~ ^[0-9a-f]{40}$ ]] ||
    die "Invalid catalog entry for $model ($format)."
  [[ "$model" != .* && "$repo" != .* && "$model" != */.* && "$repo" != */.* ]] ||
    die "Invalid repository path for $model ($format)."
  [[ "$format" == gguf && -n "$pattern" && "$pattern" != - || "$format" == mlx && "$pattern" == - ]] ||
    die "Invalid format or path filter for $model."

  request "$hub/api/models/$repo/revision/$revision?blobs=true" |
    jq -ce --arg model "$model" --arg format "$format" --arg repo "$repo" \
      --arg revision "$revision" --arg pattern "$pattern" --arg hub "$hub" '
      def metadata: test("(^|/)(README[^/]*|LICENSE[^/]*|NOTICE[^/]*|COPYING[^/]*)$"; "i");
      def safe_path:
        split("/") | all(. != "" and . != "." and . != ".." and (test("[[:cntrl:]]") | not));
      if .sha != $revision or .gated != false then error("unavailable public revision: " + $repo) else . end
      | [ .siblings[] | select($format == "mlx" or (.rfilename | test($pattern) or metadata)) ] as $files
      | if any($files[]; .rfilename | endswith(if $format == "gguf" then ".gguf" else ".safetensors" end))
        then {
          model: $model, format: $format, repository: $repo, revision: $revision,
          files: [$files[] |
            if (.rfilename | safe_path | not) or (.rfilename | endswith(".part"))
              or (.size | type != "number" or . < 0 or floor != .)
            then error("invalid file metadata: " + .rfilename) else . end
            | if .lfs != null or .size >= 16777216
              then if (.lfs.sha256 // "" | test("^[0-9a-f]{64}$")) then . else error("invalid SHA-256: " + .rfilename) end
              else if (.blobId // "" | test("^[0-9a-f]{40}$")) then . else error("invalid Git blob: " + .rfilename) end
              end
            | {
              path: ($model + "/" + $format + "/" + $revision + "/" + .rfilename),
              url: ($hub + "/" + $repo + "/resolve/" + $revision + "/" +
                (.rfilename | split("/") | map(@uri) | join("/"))),
              size, sha256: .lfs.sha256, git_blob: .blobId
            }]
          }
        else error("no checkpoint files selected: " + $repo) end'
done < "$script_dir/catalog.tsv" > "$scratch/snapshots.jsonl"

jq -es --args '
  if length > 0 and (group_by(.model) | all((map(.format) | sort) == ["gguf","mlx"])) and
      ([.[].files[].path] | length == (unique | length))
  then (map(.model) | unique) as $models
    | ($ARGS.positional - $models) as $unknown
    | if $unknown != [] then error("unknown excluded model: " + ($unknown | join(", "))) else . end
    | map(select(.model as $model | $ARGS.positional | index($model) | not))
    | if length == 0 then error("no models selected") else . end
  else error("catalog must list one GGUF and one MLX snapshot per model with unique paths") end
' ${exclusions[@]+"${exclusions[@]}"} < "$scratch/snapshots.jsonl" > "$scratch/catalog.json"

jq -e --arg selection "$selection" '
  (group_by(.format) | map({
    format: .[0].format, total_bytes: ([.[].files[].size] | add)
  })) as $totals
  | ($totals | map(select($selection == "auto" or .format == $selection))
    | min_by([.total_bytes, .format])) as $chosen
  | $chosen + {snapshots: map(select(.format == $chosen.format))}
' "$scratch/catalog.json" > "$scratch/manifest.json"

printf 'Model\tFormat\tBytes\tRepository\tRevision\n'
jq -r '
  (.[] | [.model, .format, ([.files[].size] | add), .repository, .revision] | @tsv),
  (group_by(.format)[] | "\(.[0].format) total: \([.[].files[].size] | add) bytes")
' "$scratch/catalog.json"
total=$(jq -r '.total_bytes' "$scratch/manifest.json")
printf 'Selected: %s (%s bytes)\n' "$(jq -r '.format' "$scratch/manifest.json")" "$total"
if [[ "$total" -ge "$limit" ]]; then
  if [[ "$mode" == --download ]]; then
    die "Selected format exceeds the archive budget of under $limit bytes."
  fi
  printf 'Over budget: archive must stay under %s bytes\n' "$limit"
fi
[[ "$mode" == --download ]] || exit 0

if command -v sha256sum >/dev/null; then
  checksum=(sha256sum)
elif command -v shasum >/dev/null; then
  checksum=(shasum -a 256)
else
  die "Install sha256sum or shasum to verify downloads."
fi
command -v git >/dev/null || die "Install git to verify archive metadata."

mkdir -p -- "$destination"
cd -- "$destination"
mkdir -- .archive-lock || die "Archive is locked: $(pwd)/.archive-lock"
lock=.archive-lock

jq -r '.snapshots[].files[] | [.path, .url, .size, (.sha256 // "-"), (.git_blob // "-")] | @tsv' \
  "$scratch/manifest.json" > "$scratch/files.tsv"

bytes() { wc -c < "$1"; }

verify_file() {
  local file=$1 expected=$2 sha=$3 blob=$4 actual
  [[ $(bytes "$file") -eq "$expected" ]] || return 1
  if [[ "$sha" != - ]]; then
    actual=$("${checksum[@]}" < "$file")
    [[ "${actual%% *}" == "$sha" ]]
  elif [[ "$blob" != - ]]; then
    [[ $(git -C "$scratch" hash-object --no-filters --stdin < "$file") == "$blob" ]]
  fi
}

remaining=0
while IFS=$'\t' read -r path url size sha blob; do
  for file in "$path" "$path.part"; do
    [[ ! -L "$file" && ( ! -e "$file" || -f "$file" ) ]] || die "Archive path is not a regular file: $file"
  done
  if [[ -f "$path" ]]; then
    [[ $(bytes "$path") -eq "$size" ]] || die "Existing archive file has the wrong size: $path"
  else
    partial=0
    if [[ -f "$path.part" ]]; then
      partial=$(bytes "$path.part")
      [[ $partial -le $size ]] || die "Partial file exceeds expected size: $path.part"
    fi
    remaining=$((remaining + size - partial))
  fi
done < "$scratch/files.tsv"

stored=$(find . -type f -exec sh -c 'for file do wc -c < "$file" || exit; done' sh {} + |
  awk '{ sum += $1 } END { printf "%.0f\n", sum }')
projected=$((stored + remaining + $(bytes "$scratch/manifest.json")))
[[ "$projected" -lt "$limit" ]] || die "Archive would reach $projected bytes. Budget: under $limit bytes."

available=$(df -Pk . | awk 'NR == 2 { printf "%.0f\n", $4 * 1024 }')
if [[ "$available" =~ ^[0-9]+$ && "$remaining" -gt "$available" ]]; then
  die "Archive needs $remaining more bytes. Available: $available bytes."
fi

while IFS=$'\t' read -r path url size sha blob; do
  mkdir -p -- "${path%/*}"
  if [[ -f "$path" ]]; then
    verify_file "$path" "$size" "$sha" "$blob" || die "Existing archive file failed verification: $path"
    continue
  fi
  part="$path.part"
  if [[ ! -f "$part" || $(bytes "$part") -lt "$size" ]]; then
    printf 'Downloading %s\n' "$path" >&2
    request --continue-at - --output "$part" "$url"
  fi
  if ! verify_file "$part" "$size" "$sha" "$blob"; then
    [[ $(bytes "$part") -lt "$size" ]] || rm -- "$part"
    die "Downloaded file failed verification: $path"
  fi
  mv -- "$part" "$path"
done < "$scratch/files.tsv"

cp -- "$scratch/manifest.json" "$lock/manifest.json"
mv -f -- "$lock/manifest.json" manifest.json
