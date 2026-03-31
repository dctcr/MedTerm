# MedTerm

**MedTerm** is a text-first **FHIR terminology study tool** built primarily in **Go**.

It started as a CLI project and is gradually expanding into a local web UI. The goal is simple: make it easier to explore medical terminology, look up codes, expand value sets, and attach personal study notes in a way that feels lightweight and useful.

---
## What it does

MedTerm currently supports:

- Pinging a FHIR terminology server
- Expanding ValueSets
- Looking up codes in code systems
- Saving personal notes tied to specific codes
- Storing shorthand references for frequently used ValueSets and systems
- Serving a local web UI alongside the CLI workflow

---
## Why it exists
  
MedTerm is a fun and practical project built to help with studying medical terminology for medical school while also serving as a hands-on way to learn more about:

- Go CLI design  
- local web app development  
- FHIR terminology workflows  
- SQLite-backed local storage  

---
## Project direction

The main focus is still the CLI, with the web UI being built alongside it and shaped from the same core functionality.

It is designed to scale into a more complete local study tool, including things like:

- richer terminology browsing
- better note and reference management
- cleaner local web workflows
- expanded study-focused features over time

---
## Usage
  
```bash  
MedTerm - FHIR terminology study tool (text-first)

Usage:
  medterm ping
  medterm expand --valueset-url <canonical> [--filter <text>] [--count N] [--offset N]
  medterm lookup --system <uri> --code <code>
  medterm serve [--addr 127.0.0.1:8080]

  medterm note add  --system <uri> --code <code> [--text <note>]
  medterm note show --system <uri> --code <code>
  
  medterm ref add <valueset|system> <name> <url>
  medterm ref list [valueset|system]

  Shorthand:
    medterm expand <valueset-url-or-alias>
    medterm lookup <system-uri-or-alias> <code>

Config (env vars):
  MEDTERM_FHIR_BASE_URL   Base FHIR URL (default: https://tx.fhir.org/r4)
  MEDTERM_FHIR_BEARER     Optional Bearer token
  MEDTERM_DB_PATH         SQLite path (default: medterm.db)

Examples:
  medterm note add --system http://hl7.org/fhir/administrative-gender --code male --text "Used for admin sex..."
  echo "multi-line note" | medterm note add --system ... --code ...
```

---
## Notes
MedTerm is a personal learning project, but it is being built to be genuinely useful. The aim isn't just experimenting, but creating a tool that makes studying and working with medical terminology easier.

---
## License
This project is currently unlicensed.