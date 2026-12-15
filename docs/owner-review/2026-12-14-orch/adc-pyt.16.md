# adc-pyt.14-.16 — Copy buttons and the Generate confirmation (docs/00 §27 items 4-6)

1. ACCEPTED: How the UI knows an existing Credential "has a stored value". The API exposes no
   has-value flag; a value is required on create, so every existing Credential has one. Chosen:
   on edit, Generate always asks first. If a has-value flag is added later, the check becomes
   that flag (one line in web/src/forms/CredentialForm.tsx).
2. ACCEPTED: The Endpoint form and the Credential page share one component
   (web/src/components/CopyCredentialValue.tsx); its accessible name is the visible label "Copy",
   the Credential name is in the tooltip.
