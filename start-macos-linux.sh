#!/bin/sh
# Biomechanischer Hornhautzwilling – Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
# Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.
# Startet den Hornhautzwilling. Ist Go installiert, wird das Programm vorher aus dem Quelltext gebaut.
cd "$(dirname "$0")"
case "$(uname -s)-$(uname -m)" in
  Darwin-arm64) B=bin/hornhautzwilling-macos-arm64 ;;
  Darwin-*)     B=bin/hornhautzwilling-macos-amd64 ;;
  *)            B=bin/hornhautzwilling-linux-amd64 ;;
esac
if command -v go >/dev/null 2>&1; then
  mkdir -p bin
  go build -o "$B" ./cmd/server || exit 1
elif [ ! -f "$B" ]; then
  echo "Programm $B fehlt und Go ist nicht installiert."
  echo "Entweder Go installieren (brew install go) oder den Ordner bin/ aus dem Zip-Paket hierher kopieren."
  exit 1
fi
chmod +x "$B"
exec "$B" -open "$@"
