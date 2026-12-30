# Stable release preparation (2026-12-30)

This is a release-engineering branch, not a stable release or a signed approval. The preparation branch now stages source version 3.0.0. Public rc.4 remains frozen and published; no stable tag has been authorized by this commit.

## Evidence

- Candidate commit c0b2232c9e43ab4dad885ef7219c9ad30ea05e5d; [Core CI](https://github.com/naisiliang/lchuang-image-api/actions/runs/52596212076) and [candidate publication](https://github.com/naisiliang/lchuang-image-api/actions/runs/52596212128).
- Maintainer-supplied supplemental report: 11/12 combined live image deliveries, 14 POSTs, two retries, 10 visual passes, one historical needs_review, one unavailable. E03 exhausted three 503 responses, E04/E05 resumed successfully. No fourth request. The existing Gemini batch is incomplete. E06 follow-up passed. No established new business-code defect.
- Windows x64 archive provenance and member checks were reported verified. Native x64 Windows/Linux/macOS CI retained. No new actual requests were sent by this branch.

## Final closure

1. After gateway recovery, run one new E03 replacement task with the same model/route/reference/tier and preserve old evidence. Check technical and visual quality. A replacement plus E04/E05 is a completed logical series across jobs, not a three-of-three single-job success. Obtain explicit maintainer acceptance of that documented closure or run a new three-item batch if strict single-job completeness is required.
2. Review the pre-existing configuration hash difference locally without revealing the key or contents; record current approved binding and whether the change was expected. Do not rewrite the prior hashes.
3. Obtain maintainer approval: Windows x64, Linux amd64, macOS Intel supported; Windows ARM64 experimental; no native Apple Silicon/Linux ARM64 claim. Windows Authenticode and macOS signing/notarization absent. GitHub provenance is separate.
4. Only after acceptance, create STABLE_RELEASE_APPROVAL.json with release_tag, candidate_tag, candidate_commit, maintainer_approved, live_matrix_pass, unsigned_platforms_accepted, configuration_reviewed, stable_platforms, experimental_platforms and nonempty sanitized evidence. All four approval booleans must be true and supported by actual evidence. Use the exact platform lists specified in scripts/release_policy.py. Do not add private reports or images to the public repository.
5. Set VERSION to 3.0.0 and update release docs. Keep business source unchanged. Run final CI. Merge reviewed commit to main and create the exact v3.0.0 tag only after approval. Stable main pushes do not publish; matching stable tags require approval and source-diff verification. Build new archives, do not rename candidate archives. Validate all checksums, provenance and publication status. No prerelease flag for stable.
6. Verify installed stable package offline against its actual commit and preserve configuration and history. Do not call the release signed or promise perfect model output.

The release-engineering policy passed Core CI 52767708195 on commit 6b94910. E03-R1 has since passed and the maintainer-provided report gives functional GO for the completed logical product series. The report confirms platform scope and signing limitations. The pre-existing configuration hash difference remains pending explicit maintainer confirmation of the current intended configuration. This branch contains no stable approval record; final source CI and stable tag builds are distinct checks.

## Approval recorded (2026-12-31)

Maintainer approval and confirmation of intended current configuration have now been obtained and recorded in STABLE_RELEASE_APPROVAL.json. The historical hash discrepancy has not been explained or erased. The completed logical series across jobs is accepted as functional evidence; the original 503 failure remains preserved. All remaining actions are exact-source CI, fast-forward integration, matching stable tag, package validation, provenance and publication verification. Stable package installation verification follows publication. No new generation requests were sent for this promotion.
