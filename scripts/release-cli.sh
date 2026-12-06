#!/usr/bin/env bash
# Cut a Fleetloom CLI release: tag vX.Y.Z on main and push to trigger GoReleaser.
# Full checklist: docs/release.md
set -euo pipefail

usage() {
  cat <<'EOF'
Usage: scripts/release-cli.sh <X.Y.Z> [--dry-run] [--skip-tests] [--yes]

Creates annotated tag vX.Y.Z on origin/main and pushes it (triggers .github/workflows/release.yml).

Options:
  --dry-run      Print actions only; do not tag or push
  --skip-tests   Skip go test ./...
  --yes          Do not prompt for confirmation

Examples:
  scripts/release-cli.sh 0.4.0 --dry-run
  scripts/release-cli.sh 0.4.0
EOF
}

VERSION=""
DRY_RUN=0
SKIP_TESTS=0
ASSUME_YES=0

for arg in "$@"; do
  case "$arg" in
    -h|--help)
      usage
      exit 0
      ;;
    --dry-run) DRY_RUN=1 ;;
    --skip-tests) SKIP_TESTS=1 ;;
    --yes|-y) ASSUME_YES=1 ;;
    -*)
      echo "unknown option: $arg" >&2
      usage >&2
      exit 2
      ;;
    *)
      if [[ -n "$VERSION" ]]; then
        echo "unexpected argument: $arg" >&2
        usage >&2
        exit 2
      fi
      VERSION="$arg"
      ;;
  esac
done

if [[ -z "$VERSION" ]]; then
  usage >&2
  exit 2
fi

if [[ ! "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9.]+)?$ ]]; then
  echo "version must look like X.Y.Z (got: $VERSION)" >&2
  exit 2
fi

TAG="v${VERSION}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

if ! git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  echo "not a git repository" >&2
  exit 1
fi

if [[ -n "$(git status --porcelain)" ]]; then
  echo "working tree is dirty; commit or stash first" >&2
  git status -sb >&2
  exit 1
fi

git fetch origin main --tags

LOCAL_MAIN="$(git rev-parse main 2>/dev/null || true)"
ORIGIN_MAIN="$(git rev-parse origin/main)"
HEAD="$(git rev-parse HEAD)"

if [[ "$HEAD" != "$ORIGIN_MAIN" ]]; then
  echo "HEAD ($HEAD) is not origin/main ($ORIGIN_MAIN)." >&2
  echo "Checkout and update main first: git checkout main && git pull" >&2
  exit 1
fi

if [[ -n "$LOCAL_MAIN" && "$LOCAL_MAIN" != "$ORIGIN_MAIN" ]]; then
  echo "local main differs from origin/main; run: git checkout main && git pull" >&2
  exit 1
fi

if git rev-parse "$TAG" >/dev/null 2>&1; then
  echo "tag $TAG already exists locally" >&2
  exit 1
fi

if git ls-remote --exit-code --tags origin "refs/tags/$TAG" >/dev/null 2>&1; then
  echo "tag $TAG already exists on origin" >&2
  exit 1
fi

if [[ "$SKIP_TESTS" -eq 0 ]]; then
  echo "→ go test ./..."
  go test ./...
else
  echo "→ skipping tests (--skip-tests)"
fi

echo
echo "Ready to release CLI $TAG from origin/main"
echo "  commit: $(git rev-parse --short HEAD) $(git log -1 --pretty=%s)"
echo "  action: annotated tag + push → GoReleaser + Homebrew cask"
echo

if [[ "$ASSUME_YES" -eq 0 ]]; then
  read -r -p "Proceed? [y/N] " reply
  case "$reply" in
    y|Y|yes|YES) ;;
    *)
      echo "aborted"
      exit 1
      ;;
  esac
fi

if [[ "$DRY_RUN" -eq 1 ]]; then
  echo "dry-run: would run:"
  echo "  git tag -a $TAG -m \"Release $TAG\""
  echo "  git push origin $TAG"
  exit 0
fi

git tag -a "$TAG" -m "Release $TAG"
git push origin "$TAG"

echo
echo "Pushed $TAG. Watch: https://github.com/Rouche01/fleetloom/actions"
echo "After green: brew update && brew upgrade --cask fleetloom && fleetloom version"
echo "Checklist: docs/release.md"
