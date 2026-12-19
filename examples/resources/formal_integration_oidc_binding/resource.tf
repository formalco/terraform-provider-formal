# One integration per issuer: each Kubernetes service account authenticates as its own machine user.
resource "formal_integration_oidc" "eks_prod" {
  name               = "eks-prod"
  issuer             = "https://oidc.eks.us-east-1.amazonaws.com/id/EXAMPLE"
  claim_condition    = "claims['kubernetes.io'].namespace == 'formal'"
  subject_expression = "claims.sub"
}

resource "formal_user" "ci" {
  type = "machine"
  name = "eks-ci"
}

resource "formal_user" "reporting" {
  type = "machine"
  name = "eks-reporting"
}

resource "formal_integration_oidc_binding" "ci" {
  integration_oidc_id = formal_integration_oidc.eks_prod.id
  subject             = "system:serviceaccount:formal:ci"
  machine_user_id     = formal_user.ci.id
}

resource "formal_integration_oidc_binding" "reporting" {
  integration_oidc_id = formal_integration_oidc.eks_prod.id
  subject             = "system:serviceaccount:formal:reporting"
  machine_user_id     = formal_user.reporting.id
}

resource "formal_connector" "prod" {
  name = "eks-prod"
}

# The connector's own pod authenticates as the connector, so it needs no API key.
resource "formal_integration_oidc_binding" "connector" {
  integration_oidc_id = formal_integration_oidc.eks_prod.id
  subject             = "system:serviceaccount:formal:connector"
  connector_id        = formal_connector.prod.id
}
