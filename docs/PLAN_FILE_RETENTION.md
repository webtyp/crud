---
PLAN: "feat!: every entity with a file declares how long its file lives"
---

> Read AGENTS.md at the repo root before any change. Moved here when ARCHITECTURE_MASTER_PLAN closed (2026-12-07).

**D87 (P71-A), decided:** every entity with a file declares how long its file lives — it does not compile without a term.
A task in `appkit` applies it: `DeleteWhenDue` deletes; `ListWhenDue` only lists it as "can be deleted" (clinical files:
at least 15 years after the patient's last record, never deleted automatically, FICHA_CLINICA_DOCUMENTOS D15).
Where the declaration lives (`model.Definition`, beside `Allow`/`Rules`, or the file field of `input`) is answered in the
`## Design gate` of this plan (**api-design**). Consumers: `clinical_encounter` (photos of the visit), `misitio` (assets).
