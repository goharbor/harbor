/* Reclassify cosign v3 attestation bundles that were stored as signatures. */
UPDATE artifact_accessory
SET type = 'attestation.sigstore'
WHERE type = 'signature.cosign'
  AND artifact_id IN (
    SELECT id
    FROM artifact
    WHERE annotations->>'dev.sigstore.bundle.predicateType' IS NOT NULL
      AND annotations->>'dev.sigstore.bundle.predicateType' <> 'https://sigstore.dev/cosign/sign/v1'
  );
