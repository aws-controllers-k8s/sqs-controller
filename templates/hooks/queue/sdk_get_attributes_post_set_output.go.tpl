	// SQS reports a default of 300 only while SSE-KMS is on, so report it only when declared.
	if r.ko.Spec.KMSDataKeyReusePeriodSeconds == nil {
		ko.Spec.KMSDataKeyReusePeriodSeconds = nil
	}
	if tags, err := rm.getTags(ctx, r); err != nil {
		return nil, err
	} else {
		ko.Spec.Tags = fromACKTags(tags, nil)
	}
