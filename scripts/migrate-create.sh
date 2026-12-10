#!/bin/sh
# Create the next migration file in a goose SQL migrations directory.
#
# Usage: scripts/migrate-create.sh <migrations-dir> <name>
#
# The number is the highest existing number plus one, written with the same
# number of digits as the existing files (three when the directory is empty),
# so the new file sorts and reads like the ones already there. The content is
# the template "goose create <name> sql" writes.
set -eu

if [ "$#" -ne 2 ]; then
	echo "usage: $0 <migrations-dir> <name>" >&2
	exit 2
fi
dir=$1
name=$2

case $name in
'' | *[!a-z0-9_]*)
	echo "migration name must be lower case letters, digits and underscores: got '$name'" >&2
	exit 1
	;;
esac
if [ ! -d "$dir" ]; then
	echo "migrations directory not found: $dir" >&2
	exit 1
fi

last=0
width=3
for f in "$dir"/[0-9]*_*.sql; do
	[ -e "$f" ] || continue
	base=${f##*/}
	number=${base%%_*}
	[ "${#number}" -gt "$width" ] && width=${#number}
	# Strip leading zeros without treating the number as octal.
	value=$(printf '%s' "$number" | sed 's/^0*//')
	value=${value:-0}
	[ "$value" -gt "$last" ] && last=$value
done

file=$(printf '%s/%0*d_%s.sql' "$dir" "$width" $((last + 1)) "$name")
if [ -e "$file" ]; then
	echo "$file already exists" >&2
	exit 1
fi

cat >"$file" <<'SQL'
-- +goose Up
-- +goose StatementBegin
SELECT 'up SQL query';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
SELECT 'down SQL query';
-- +goose StatementEnd
SQL
echo "Created new file: $file"
