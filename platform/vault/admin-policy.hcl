# Vault policy "admin": full rights on every path, sudo included, so the owner can manage Vault
# without the root token (ported from the spike's deploy/dev-cluster/admin-policy.hcl).
# Attached to nothing on the MVP cluster yet: the owner's login method depends on owner
# question 4 of adc-njl.1 (Vault exposure). Narrow it once the console's paths are designed.
path "*" {
  capabilities = ["create", "read", "update", "patch", "delete", "list", "sudo"]
}
