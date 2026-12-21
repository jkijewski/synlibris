#!/bin/sh
# Makes the public repository's first commit: the files of the current commit
# (nothing that git ignores), as ONE new commit with no history, authored with
# the GitHub no-reply address. Refuses when a file holds something private.
# Usage: scripts/make-public-tree.sh <new folder> [private patterns file]
#   The patterns file (default: ../private-patterns.txt, next to the
#   repository and never in it) lists, one per line, words that must not be
#   published: your e-mail address, public IP, DDNS name, NAS name and so on.
# Then: cd <new folder> && git remote add origin git@github.com:<you>/synlibris.git && git push -u origin main
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT=${1:?usage: make-public-tree.sh <new folder> [patterns file]}
PATTERNS=${2:-$ROOT/../private-patterns.txt}
AUTHOR=${SYNLIBRIS_PUBLIC_AUTHOR:-"Jacek Kijewski <jkijewski@users.noreply.github.com>"}
[ ! -e "$OUT" ] || { echo "$OUT exists already" >&2; exit 1; }
if [ -n "$(git -C "$ROOT" status --porcelain)" ]; then
	echo "Commit your changes first: the public tree is made from HEAD." >&2
	exit 1
fi
mkdir -p "$OUT"
git -C "$ROOT" archive HEAD | tar -x -C "$OUT"

fail=0
problem() { echo "PRIVATE: $*" >&2; fail=1; }
# files that never belong in the repository
for f in $(cd "$OUT" && find . -name '*.jks' -o -name '*.keystore' -o -name 'keystore.properties' -o -name '.secrets*' -o -name 'local.properties' -o -name '*.db' -o -path '*/private-testdata/*'); do
	problem "file $f"
done
# home folders and e-mail addresses other than examples and public contacts
grep -rnI -E '/home/[a-z][a-z0-9_-]*/|/Users/[A-Za-z]' "$OUT" | grep -v '/home/<you>' | while read -r l; do echo "PRIVATE: $l" >&2; done
grep -rnI -E '/home/[a-z][a-z0-9_-]*/|/Users/[A-Za-z]' "$OUT" | grep -qv '/home/<you>' && fail=1
mails=$(grep -rhoI -E '[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[a-z]{2,}' "$OUT" --exclude=package-lock.json --exclude=THIRD_PARTY_NOTICES.txt |
	grep -v -E '@example\.(com|org)$|@users\.noreply\.github\.com$|^bnisbn@bn\.org\.pl$|^git@github\.com$' | sort -u)
[ -z "$mails" ] || problem "e-mail addresses: $mails"
# the maintainer's own list
if [ -f "$PATTERNS" ]; then
	while IFS= read -r p; do
		[ -n "$p" ] || continue
		if grep -rqiIF -- "$p" "$OUT"; then problem "'$p' in $(grep -rliIF -- "$p" "$OUT" | sed "s#^$OUT/##" | tr '\n' ' ')"; fi
	done < "$PATTERNS"
else
	echo "note: no $PATTERNS, so only the general checks ran" >&2
fi
if [ "$fail" = 1 ]; then
	echo "Nothing was committed. Fix the files above in the repository, commit, and run this again (after rm -rf $OUT)." >&2
	exit 1
fi

cd "$OUT"
git init -q -b main
git add -A
GIT_AUTHOR_NAME=${AUTHOR% <*} GIT_AUTHOR_EMAIL=$(echo "$AUTHOR" | sed 's/.*<\(.*\)>/\1/') \
GIT_COMMITTER_NAME=${AUTHOR% <*} GIT_COMMITTER_EMAIL=$(echo "$AUTHOR" | sed 's/.*<\(.*\)>/\1/') \
	git -c commit.gpgsign=false commit -q -m "SynLibris $(cat VERSION)"
echo "$OUT: one commit, $(git ls-files | wc -l) files, author $AUTHOR"
