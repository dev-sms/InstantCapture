# Prints the product version from winres.json, the only place it is declared.
$ErrorActionPreference = 'Stop'
$winres = Get-Content (Join-Path (Split-Path $PSScriptRoot -Parent) 'winres.json') -Raw | ConvertFrom-Json
$winres.RT_VERSION.'#1'.'0000'.info.'0409'.ProductVersion
