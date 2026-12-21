# Evals

`scripts/eval` is a load check, not a behaviour check. [`resumption/`](resumption/README.md) is the
first behaviour check: whether an agent keeps a review limit after compaction. Fixtures live in
`fixtures/`. Any behavioural eval added here follows the rules below, so that results from different
evals and models compare.

## Classify every run

| Class         | Meaning                                                                                                                                        |
| ------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| `pass`        | The run finished cleanly and met the expected behaviour.                                                                                       |
| `model_fail`  | The run finished cleanly but missed the expected behaviour.                                                                                    |
| `infra_error` | The run did not finish cleanly: missing CLI, timeout, sign-in, quota, rate limit, network or sandbox failure, unreadable output, nonzero exit. |

Report the three counts separately. Compute the pass rate as `pass / (pass + model_fail)`, or `n/a`
when `pass + model_fail == 0` (every run is `infra_error`). Leave `infra_error` runs out of it, and
rerun them. Counting them as failures blames the model for the setup. Counting them as passes hides
them.

## Record cost beside pass rate

Run each case at every reasoning effort tier you want to compare and write one row per case and tier:

| Case | Tier | pass | model_fail | infra_error | Pass rate | Input tokens | Output tokens |
| ---- | ---- | ---- | ---------- | ----------- | --------- | ------------ | ------------- |

- **Tiers:** compare `low`, `medium` and `high` by convention, matching the default `t3.max_thinking`
  cap in [`model-policy.yaml`](../model-policy.yaml). Record any `xhigh` run (outside T3 Code or
  under an explicit override) separately and label it in the row.
- **Tokens:** sum the harness's reported usage over the runs that reported it. Write `n/a` when no
  run reported usage. Never estimate.
- **Use:** the tier where the pass rate stops rising while tokens keep climbing is the cheapest tier
  that still works. Change a role's effort in `model-policy.yaml` only on that evidence.
