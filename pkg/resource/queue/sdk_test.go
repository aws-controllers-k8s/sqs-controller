// Copyright Amazon.com Inc. or its affiliates. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License"). You may
// not use this file except in compliance with the License. A copy of the
// License is located at
//
//     http://aws.amazon.com/apache2.0/
//
// or in the "license" file accompanying this file. This file is distributed
// on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either
// express or implied. See the License for the specific language governing
// permissions and limitations under the License.

package queue

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	ackmetrics "github.com/aws-controllers-k8s/runtime/pkg/metrics"
	"github.com/aws/aws-sdk-go-v2/aws"
	svcsdk "github.com/aws/aws-sdk-go-v2/service/sqs"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	svcapitypes "github.com/aws-controllers-k8s/sqs-controller/apis/v1alpha1"
)

const (
	testQueueURL           = "https://sqs.us-west-2.amazonaws.com/111122223333/q"
	testGetAttributesReply = `{"Attributes":{"QueueArn":"arn:aws:sqs:us-west-2:111122223333:q","KmsMasterKeyId":"alias/aws/sqs","KmsDataKeyReusePeriodSeconds":"300","DelaySeconds":"0"}}`
)

func newFakeSQSResourceManager(t *testing.T) *resourceManager {
	t.Helper()
	httpClient := smithyhttp.ClientDoFunc(func(req *http.Request) (*http.Response, error) {
		var body string
		switch target := req.Header.Get("X-Amz-Target"); target {
		case "AmazonSQS.GetQueueAttributes":
			body = testGetAttributesReply
		case "AmazonSQS.ListQueueTags":
			body = `{"Tags":{}}`
		default:
			t.Fatalf("unexpected SQS call %q", target)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/x-amz-json-1.0"}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	})
	return &resourceManager{
		metrics: ackmetrics.NewMetrics("sqs"),
		sdkapi: svcsdk.New(svcsdk.Options{
			Region:           "us-west-2",
			Credentials:      aws.AnonymousCredentials{},
			RetryMaxAttempts: 1,
			HTTPClient:       httpClient,
		}),
	}
}

func newSSEKMSQueue(reusePeriod *string) *resource {
	return &resource{ko: &svcapitypes.Queue{
		Spec: svcapitypes.QueueSpec{
			QueueName:                    aws.String("q"),
			KMSMasterKeyID:               aws.String("alias/aws/sqs"),
			DelaySeconds:                 aws.String("0"),
			KMSDataKeyReusePeriodSeconds: reusePeriod,
		},
		Status: svcapitypes.QueueStatus{
			QueueURL: aws.String(testQueueURL),
		},
	}}
}

func TestSdkFind_KMSDataKeyReusePeriodSecondsDefaultNotReportedWhenUndeclared(t *testing.T) {
	ctx := context.Background()

	t.Run("undeclared", func(t *testing.T) {
		rm := newFakeSQSResourceManager(t)
		desired := newSSEKMSQueue(nil)
		latest, err := rm.sdkFind(ctx, desired)
		if err != nil {
			t.Fatalf("sdkFind: %v", err)
		}
		if got := latest.ko.Spec.KMSDataKeyReusePeriodSeconds; got != nil {
			t.Errorf("latest KMSDataKeyReusePeriodSeconds = %q, want nil", *got)
		}
		if newResourceDelta(desired, latest).DifferentAt("Spec.KMSDataKeyReusePeriodSeconds") {
			t.Error("delta reports Spec.KMSDataKeyReusePeriodSeconds for an undeclared field")
		}
	})

	t.Run("declared", func(t *testing.T) {
		rm := newFakeSQSResourceManager(t)
		desired := newSSEKMSQueue(aws.String("600"))
		latest, err := rm.sdkFind(ctx, desired)
		if err != nil {
			t.Fatalf("sdkFind: %v", err)
		}
		if got := latest.ko.Spec.KMSDataKeyReusePeriodSeconds; got == nil || *got != "300" {
			t.Errorf("latest KMSDataKeyReusePeriodSeconds = %v, want \"300\"", got)
		}
		if !newResourceDelta(desired, latest).DifferentAt("Spec.KMSDataKeyReusePeriodSeconds") {
			t.Error("delta does not report drift on a declared Spec.KMSDataKeyReusePeriodSeconds")
		}
	})
}
