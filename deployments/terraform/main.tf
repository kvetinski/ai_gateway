terraform {
  required_version = ">= 1.5"
  required_providers {
    helm = {
      source  = "hashicorp/helm"
      version = "2.17.0"
    }
  }
}

provider "helm" {
  kubernetes {
    config_path    = abspath("${path.module}/../../reports/kubeconfig")
    config_context = "kind-ai-gateway"
  }
}

locals {
  obs   = "${path.module}/../../observability"
  chart = "${path.module}/../helm/monitoring"
}

resource "helm_release" "monitoring" {
  name             = "telemetry"
  namespace        = "ai-gateway"
  create_namespace = true
  chart            = local.chart
  wait             = true
  atomic           = true
  values = [yamlencode({
    revision = sha256(join("", [for f in sort(tolist(fileset(local.chart, "**"))) : filesha256("${local.chart}/${f}")]))
    configs = {
      collector = { "collector.yaml" = file("${local.obs}/collector.yaml") }
      prometheus = {
        "alerts.yml"     = file("${local.obs}/alerts.yml")
        "prometheus.yml" = replace(file("${local.obs}/prometheus.yml"), "static_configs:\n      - targets: [\"gateway:8080\"]", "dns_sd_configs:\n      - names: [gateway-metrics.ai-gateway.svc.cluster.local]\n        type: A\n        port: 8080")
      }
      grafana = merge({
        "datasources.yaml" = file("${local.obs}/provisioning/datasources/services.yaml")
        "dashboards.yaml"  = file("${local.obs}/provisioning/dashboards/default.yaml")
      }, { for f in fileset("${local.obs}/dashboards", "*.json") : f => file("${local.obs}/dashboards/${f}") })
    }
  })]
}
