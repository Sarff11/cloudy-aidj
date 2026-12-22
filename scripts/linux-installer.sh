#!/bin/sh
# linux-installer.sh INSTALL.SH
#
# Has the install.sh that mygo build writes install the version for the
# system's GTK on Linux: this one, whose manifests are
# update-linux-<arch>-gtk4.json (see release-linux.yml), or where its
# check_gtk finds no GTK 4.14, instead of failing, the last version drawing
# with GTK 3, which update-linux-<arch>.json still names.
set -eu

file="$1"
new="$file.new"
sed \
	-e 's|^	check_gtk$|	feed=-gtk4\
	if ! (check_gtk) 2>/dev/null; then\
		feed=\
		echo "This system has no GTK 4.14: installing the last version of $app_name for GTK 3" >\&2\
	fi|' \
	-e 's|^			manifest="${releases}update-$target\.json"$|			manifest="${releases}update-$target$feed.json"|' \
	"$file" >"$new"
# A later mygo may write them otherwise.
[ "$(grep -c '^	feed=-gtk4$' "$new")" = 1 ] && [ "$(grep -c 'update-$target$feed\.json"$' "$new")" = 1 ] || {
	echo "$file is not the install.sh this script knows" >&2
	rm -f "$new"
	exit 1
}
mv "$new" "$file"
