@echo off
rem Biomechanischer Hornhautzwilling - Copyright (c) 2026 Prof. Dr. Daniel Boehringer, Klinik fuer Augenheilkunde, Universitaetsklinikum Freiburg.
rem Nur fuer Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.
cd /d "%~dp0"
where go >nul 2>nul && (
  if not exist bin mkdir bin
  go build -o bin\hornhautzwilling-windows-amd64.exe .\cmd\server || (pause & exit /b 1)
)
if not exist bin\hornhautzwilling-windows-amd64.exe (echo Programm fehlt und Go ist nicht installiert. bin\ aus dem Zip-Paket kopieren oder Go installieren. & pause & exit /b 1)
bin\hornhautzwilling-windows-amd64.exe -open
pause
