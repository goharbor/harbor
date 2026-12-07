/* Reclassify cosign v3 bundles that were stored as signatures. A Sigstore
   bundle is a signature only if its predicate type is the cosign sign
   predicate; anything else, including a bundle without the annotation, is an
   attestation. */
UPDATE artifact_accessory
SET type = 'attestation.sigstore'
WHERE type = 'signature.cosign'
  AND artifact_id IN (
    SELECT id FROM artifact
    WHERE artifact_type = 'application/vnd.dev.sigstore.bundle.v0.3+json'
      AND (annotations->>'dev.sigstore.bundle.predicateType')
          IS DISTINCT FROM 'https://sigstore.dev/cosign/sign/v1'
  );
