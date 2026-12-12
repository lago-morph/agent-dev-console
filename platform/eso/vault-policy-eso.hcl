# Vault policy "eso": what External Secrets Operator may do in the KV v2 engine at adc/.
# Attached by the Kubernetes auth role "eso" (bound to SA external-secrets/external-secrets).
#
# ExternalSecret reads   -> read  on adc/data/*
# PushSecret writes      -> create/update on adc/data/*; read/create/update on adc/metadata/*
#                           (ESO stores custom_metadata managed-by=external-secrets there and
#                           checks it before overwriting an entry)
# PushSecret deletion    -> delete on adc/metadata/* (ESO's Vault provider deletes a KV v2 entry
#   (deletionPolicy:       through the metadata endpoint, i.e. all versions) and, for a
#    Delete)               property of a multi-property entry, writes the rest back to data/.
# list                   -> dataFrom.find / path listing.
# Deliberately NOT granted: adc/delete/* and adc/destroy/* (KV v2 soft delete / destroy of
# single versions). ESO's provider does not use them; if SP-24 shows a denied call to one of
# them in the audit log, that is the finding (spike README).
path "adc/data/*" {
  capabilities = ["create", "read", "update", "delete", "list"]
}
path "adc/metadata/*" {
  capabilities = ["create", "read", "update", "delete", "list"]
}
