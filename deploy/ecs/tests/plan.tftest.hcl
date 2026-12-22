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
