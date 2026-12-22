# Plans against a mocked provider, so no AWS account is needed.
mock_provider "aws" {}

variables {
  cluster_arn    = "arn:aws:ecs:eu-west-1:123456789012:cluster/c"
  vpc_id         = "vpc-1"
  subnet_ids     = ["subnet-1"]
  aidome_url     = "https://aidome.example.com"
  key_secret_arn = "arn:aws:secretsmanager:eu-west-1:123456789012:secret:key"
}

run "defaults" {
  command = plan

  assert {
    condition     = aws_ecs_service.this.desired_count == 1
    error_message = "one task must run"
  }
  assert {
    condition     = aws_ecs_service.this.network_configuration[0].assign_public_ip == false
    error_message = "no public address by default"
  }
  assert {
    condition     = length(aws_vpc_security_group_ingress_rule.scrape) == 0
    error_message = "nothing may reach the exporter by default"
  }
  assert {
    condition     = length(aws_service_discovery_service.this) == 0
    error_message = "service discovery is off by default"
  }
  assert {
    condition     = length(aws_vpc_security_group_egress_rule.aidome) == 0
    error_message = "port 443 needs no rule of its own"
  }
}

run "aidome_on_another_port" {
  command = plan
  variables {
    aidome_url = "https://aidome.example.com:8443/base"
  }
  assert {
    condition     = aws_vpc_security_group_egress_rule.aidome[0].from_port == 8443
    error_message = "the AIdome port must be reachable"
  }
}

run "private_ecr_image" {
  command = plan
  variables {
    image = "123456789012.dkr.ecr.eu-west-1.amazonaws.com/mirror/aidome-exporter:1.0.0"
  }
  assert {
    condition     = length(local.ecr_statements) == 2
    error_message = "the execution role must be able to pull from ECR"
  }
  assert {
    condition     = endswith(local.ecr_statements[1].Resource, ":ecr:eu-west-1:123456789012:repository/mirror/aidome-exporter")
    error_message = "pull rights are limited to the one repository"
  }
}

run "other_registry" {
  command = plan
  assert {
    condition     = length(local.ecr_statements) == 0
    error_message = "no ECR rights for another registry"
  }
}

run "key_given_as_a_value" {
  command = plan
  variables {
    key_secret_arn = "not-an-arn"
  }
  expect_failures = [var.key_secret_arn]
}

run "plain_http" {
  command = plan
  variables {
    aidome_url = "http://aidome.example.com"
  }
  expect_failures = [var.aidome_url]
}

run "scrapers_and_discovery" {
  command = plan
  variables {
    allowed_security_group_ids     = ["sg-1", "sg-2"]
    service_discovery_namespace_id = "ns-1"
  }
  assert {
    condition     = length(aws_vpc_security_group_ingress_rule.scrape) == 2
    error_message = "one rule for each scraper"
  }
  assert {
    condition     = length(aws_service_discovery_service.this) == 1
    error_message = "the task must be registered"
  }
}
