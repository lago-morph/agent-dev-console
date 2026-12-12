# Vault policy "admin": the owner's policy, attached by the OIDC role "owner" (vault-oidc.sh).
# Full rights on every path, sudo included, so the owner can manage Vault without the root
# token. Narrow it once the console's paths and roles are designed.
path "*" {
  capabilities = ["create", "read", "update", "patch", "delete", "list", "sudo"]
}
