from railway_sdk import define_railway, github, project, service
# This repository manages only its own resources in the environment. Other
# repositories export their own partial name.
# See https://docs.railway.com/infrastructure-as-code#multi-repo-projects
PARTIAL = "Hook-Repair-Technologies"
@define_railway
def main(ctx=None):
    HookRepairTechnologies = service(
        "Hook-Repair-Technologies",
        source=github("developerhook4-cloud/Hook-Repair-Technologies", **{ "branch": "main", "checkSuites": True }),
        build={ "buildEnvironment": "V3", "builder": "RAILPACK" },
        healthcheck="/health",
        healthcheckTimeout=120,
        replicas={ "iad": 1 },
        networking={ "privateNetworkEndpoint": "hook-repair-technologies" },
    )
    return project("focused-empathy", variables={"managed": False}, resources=[HookRepairTechnologies])
