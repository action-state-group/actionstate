"""The judgment names of `x-judgment-v1` (spec/judgment-extension-v1.md, evidencebook#1892) on the records that are
judgments: a judged clause report and a human rating. A recomputed report is not a judgment and carries none.

A human rating's payload is the Judge Record Family's closed human-rating/v1, so its preimages are not added to it:
its rubric is the one in the report it rates, and its parameters are {protocol, packet_digest} with the packet's
digest sealed in the blind-packets action that delivered it.

Every judgment cites the evidence it was made from with one `judged_from` reference and binds the judge's answer
{verdict, rationale} as `agent_output`, and `developer` names the judge. It carries the member x-judgment-v1 when
both of its preimages exist to publish: the rubric and the judge parameters, which ride in the record's payload so a
reader recomputes rubric_digest and judge_parameters_digest from them. A judge that publishes no instruction
template object has no judge parameters to publish, so its records carry no member; none is ever filled in.

The member is never the judged record's chain child: a judgment is sealed with no `chain` block, so the record it
cites may be the newest in the log.
"""
from skill_record import json_digest

MEMBER = "x-judgment-v1"
EXPERT_PROTOCOL = "evidencebook-skills/weekly-blind-expert/blind-v1"
# What the judge pin's sampling_params say about the judge's identity (developer carries it) or is a member of the
# judge parameters in its own right.
_NOT_SAMPLING = ("instruction_template_digest", "min_confidence_micros", "goose_provider", "goose_model")


def rubric_document(contract, clause_id, claim, verdicts, policy_digest=None):
    """The one published rubric a criterion is judged against: its id, the wording judged, the answers allowed and,
    when the judge read a policy document, that document's digest."""
    rubric = {"rubric_id": f"{contract}/{clause_id}", "criteria": [{"id": clause_id, "claim": claim}],
              "verdicts": sorted(verdicts)}
    if policy_digest is not None:
        rubric["policy_digest"] = policy_digest
    return rubric


def judge_parameters(template, pin_input, batched):
    """spec §2 JudgeParameters from the instruction template object the judge publishes and the judge pin's input;
    None when the judge publishes no template object."""
    if template is None:
        return None
    pinned = dict(pin_input["sampling_params"])
    sampling = {k: v for k, v in pinned.items() if k not in _NOT_SAMPLING}
    if batched:
        sampling["criteria_batched"] = True
    wrong = sorted(k for k, v in sampling.items() if not isinstance(v, (bool, int, str)))
    if wrong:
        raise ValueError(f"judge sampling_params {wrong} are not integers, strings or booleans; a judge parameters "
                         f"preimage carries no other value (write a fraction as a string)")
    parameters = {"instruction_template_digest": json_digest(template), "axes_digest": pin_input["axes_digest"],
                  "sampling_params": sampling}
    if "min_confidence_micros" in pinned:
        parameters["min_confidence_micros"] = pinned["min_confidence_micros"]
    return parameters


def expert_parameters(packet_digest):
    return {"protocol": EXPERT_PROTOCOL, "packet_digest": packet_digest}


def name_judgment(request, developer, verdict, rationale, judged_capsule_id, rubric=None, rubric_version=None,
                  parameters=None, model_hosting=None, publish_preimages=True):
    """Turn the seal request of a judgment into a named one, in place, and return it. `judged_capsule_id` is the
    evidence the judgment was made from. The member is added only with both preimages (see the module docstring).
    `publish_preimages` is off for a record whose payload shape is closed and whose preimages other sealed records
    already publish (a human rating)."""
    capsule = request["capsule"]
    capsule["Developer"] = developer
    capsule["References"] = [*(capsule.get("References") or []),
                             {"Type": "agent-action-capsule", "DigestAlg": "SHA-256", "Digest": judged_capsule_id,
                              "CitationPurpose": "judged_from"}]
    answer = {"verdict": verdict}
    if isinstance(rationale, str) and rationale:
        answer["rationale"] = rationale
    request["agent_output"] = answer
    if rubric is None or parameters is None:
        return request
    member = {"rubric_digest": json_digest(rubric), "rubric_version": rubric_version,
              "judge_parameters_digest": json_digest(parameters)}
    if model_hosting is not None:
        member["model_hosting"] = model_hosting
    capsule["ComputeMembers"] = [{"Name": MEMBER, "Value": member}]
    if publish_preimages:
        request["payload"] = {**request["payload"], "rubric": rubric, "judge_parameters": parameters}
    return request
