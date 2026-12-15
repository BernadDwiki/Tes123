package service

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unsafe"

	"github.com/Shopify/sarama"
	saramamocks "github.com/Shopify/sarama/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/baselib/dto"
	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/bootstrap"
	approvalmocks "gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/approval/service/mocks"
	approvalviewmodel "gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/approval/viewmodel"
	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/coverage/model"
	repomocks "gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/coverage/repository/mocks"
	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/coverage/viewmodel"
)

// =====================================================================
// Helpers
// =====================================================================

const testProducerName = "test-producer"

// GetMaxSvcMessageType() mengembalikan 0 kalau tidak ada pesan sama sekali
const noMsgType = dto.SvcMessageEnum(0)

var errBoom = errors.New("boom")

type testDeps struct {
	svc  *CoverageServiceImpl
	repo *repomocks.CoverageRepository
	apv  *approvalmocks.ApprovalService
	sp   *saramamocks.SyncProducer // mock sarama di dalam bootstrap.KafkaProducer
}

// setUnexported mengisi field unexported milik struct di package lain (khusus test).
func setUnexported(t *testing.T, target any, field string, value any) {
	t.Helper()
	f := reflect.ValueOf(target).Elem().FieldByName(field)
	if !f.IsValid() {
		t.Fatalf("field %q tidak ditemukan", field)
	}
	reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem().Set(reflect.ValueOf(value))
}

func newTestService(t *testing.T) *testDeps {
	t.Helper()

	repo := repomocks.NewCoverageRepository(t)
	apv := approvalmocks.NewApprovalService(t)

	sp := saramamocks.NewSyncProducer(t, nil)
	// Close() memverifikasi semua expectation producer terpenuhi.
	t.Cleanup(func() { _ = sp.Close() })

	var prod bootstrap.KafkaProducer
	setUnexported(t, &prod, "producer", sp)
	setUnexported(t, &prod, "name", testProducerName)

	return &testDeps{
		svc: &CoverageServiceImpl{
			repository: repo,
			apvSvc:     apv,
			prod:       prod,
			cfg:        &bootstrap.Container{}, // ASUMSI: CopyStruct jalan di container kosong
		},
		repo: repo,
		apv:  apv,
		sp:   sp,
	}
}

func strPtr(s string) *string { return &s }

func svcDtoWith(types ...dto.SvcMessageEnum) *dto.ServiceDto {
	d := &dto.ServiceDto{}
	for _, tp := range types {
		d.AddMessage(dto.ServiceMessage{SvcMessageType: tp, Description: "msg"})
	}
	return d
}

func newReq(id *string) *viewmodel.CoverageViewModel {
	return &viewmodel.CoverageViewModel{
		Id:       id,
		CityCode: "JKT",
		ZipCode:  "12345",
		City:     "Jakarta",
	}
}

// checkPostMessage memverifikasi pesan Kafka yang dibuat ProducePostEvent.
func checkPostMessage(m *sarama.ProducerMessage, wantEventName, wantKeyPrefix, wantKeyID, wantOp string) error {
	wantTopic := "Post." + testProducerName + "." + wantEventName
	if m.Topic != wantTopic {
		return fmt.Errorf("topic = %q, want %q", m.Topic, wantTopic)
	}

	key, err := m.Key.Encode()
	if err != nil {
		return err
	}
	if !strings.HasPrefix(string(key), wantKeyPrefix) || !strings.Contains(string(key), wantKeyID) {
		return fmt.Errorf("key = %q, want prefix %q dan id %q", key, wantKeyPrefix, wantKeyID)
	}

	body, err := m.Value.Encode()
	if err != nil {
		return err
	}
	if len(body) == 0 || !strings.Contains(string(body), wantOp) {
		return fmt.Errorf("body tidak memuat operation %q: %s", wantOp, body)
	}
	return nil
}

// expectPostEvent: mengharapkan satu pesan Post workflow coverage terkirim.
func (d *testDeps) expectPostEvent(keyID, operation string) {
	d.sp.ExpectSendMessageWithMessageCheckerFunctionAndSucceed(func(m *sarama.ProducerMessage) error {
		return checkPostMessage(m, "Coverage.Workflow.Maintenance", "Coverage.Workflow", keyID, operation)
	})
}

// =====================================================================
// SetCoverage
// =====================================================================

func TestCoverageServiceImpl_SetCoverage(t *testing.T) {
	ctx := context.Background()
	beforeModel := &model.CoverageModel{CityCode: "JKT", ZipCode: "12345", City: "Old"}
	afterModel := &model.CoverageModel{CityCode: "JKT", ZipCode: "12345", City: "Jakarta"}

	hasID := mock.MatchedBy(func(m *model.CoverageModel) bool { return m.Id != nil && *m.Id != "" })

	tests := []struct {
		name        string
		action      string
		header      dto.HeaderRequest
		req         *viewmodel.CoverageViewModel
		setup       func(d *testDeps)
		wantResp    bool
		wantMaxType dto.SvcMessageEnum
		wantErr     bool
	}{
		{
			name:   "insert tanpa approval guid -> need approval, tidak diproses",
			action: "I",
			header: dto.HeaderRequest{},
			req:    newReq(nil),
			setup: func(d *testDeps) {
				// NOTE: ekspektasi mencerminkan kode saat ini (CityCode dipakai 2x, dipisah spasi).
				// Jika bug diperbaiki, ganti menjadi "JKT 12345" dan "Create Coverage JKT 12345".
				d.apv.On("SendApproval", ctx, mock.Anything, "I", "Coverage", "Coverage", "JKT JKT",
					"Create Coverage JKT JKT", "", mock.Anything, mock.Anything, mock.Anything).
					Return(&approvalviewmodel.ApprovalObjectRsDetailViewModel{}, *svcDtoWith(), nil).Once()
				// repo.SetCoverage & Kafka tidak boleh dipanggil.
			},
			wantResp:    false,
			wantMaxType: dto.NeedApproval,
		},
		{
			name:   "insert dengan approval valid -> sukses, id di-generate",
			action: "I",
			header: dto.HeaderRequest{ApprovalGUID: "guid-1"},
			req:    newReq(nil),
			setup: func(d *testDeps) {
				d.apv.On("ValidateApproval", ctx, mock.Anything, "guid-1").Return(svcDtoWith(), nil).Once()
				d.repo.On("SetCoverage", ctx, hasID).Return(nil).Once()
				d.repo.On("GetCoverage", ctx, "JKT", "12345").Return(afterModel, nil).Once()
				d.expectPostEvent("JKT_12345", "Create")
			},
			wantResp:    true,
			wantMaxType: noMsgType,
		},
		{
			name:   "insert dengan id yang sudah ada -> id tidak diganti",
			action: "I",
			header: dto.HeaderRequest{ApprovalGUID: "guid-1"},
			req:    newReq(strPtr("existing-id")),
			setup: func(d *testDeps) {
				d.apv.On("ValidateApproval", ctx, mock.Anything, "guid-1").Return(svcDtoWith(), nil).Once()
				d.repo.On("SetCoverage", ctx, mock.MatchedBy(func(m *model.CoverageModel) bool {
					return m.Id != nil && *m.Id == "existing-id"
				})).Return(nil).Once()
				d.repo.On("GetCoverage", ctx, "JKT", "12345").Return(afterModel, nil).Once()
				d.expectPostEvent("JKT_12345", "Create")
			},
			wantResp:    true,
			wantMaxType: noMsgType,
		},
		{
			name:   "update dengan approval valid -> ambil before & after",
			action: "U",
			header: dto.HeaderRequest{ApprovalGUID: "guid-2"},
			req:    newReq(strPtr("id-1")),
			setup: func(d *testDeps) {
				d.repo.On("GetCoverage", ctx, "JKT", "12345").Return(beforeModel, nil).Twice()
				d.apv.On("ValidateApproval", ctx, mock.Anything, "guid-2").Return(svcDtoWith(), nil).Once()
				d.repo.On("SetCoverage", ctx, mock.Anything).Return(nil).Once()
				d.expectPostEvent("JKT_12345", "Update")
			},
			wantResp:    true,
			wantMaxType: noMsgType,
		},
		{
			name:   "delete dengan approval valid -> operation Delete",
			action: "D",
			header: dto.HeaderRequest{ApprovalGUID: "guid-3"},
			req:    newReq(strPtr("id-1")),
			setup: func(d *testDeps) {
				d.repo.On("GetCoverage", ctx, "JKT", "12345").Return(beforeModel, nil).Twice()
				d.apv.On("ValidateApproval", ctx, mock.Anything, "guid-3").Return(svcDtoWith(), nil).Once()
				d.repo.On("SetCoverage", ctx, mock.Anything).Return(nil).Once()
				d.expectPostEvent("JKT_12345", "Delete")
			},
			wantResp:    true,
			wantMaxType: noMsgType,
		},
		{
			name:   "update: GetCoverage (before) error",
			action: "U",
			header: dto.HeaderRequest{ApprovalGUID: "guid"},
			req:    newReq(strPtr("id-1")),
			setup: func(d *testDeps) {
				d.repo.On("GetCoverage", ctx, "JKT", "12345").Return(nil, errBoom).Once()
			},
			wantErr: true,
		},
		{
			name:   "ValidateApproval error",
			action: "I",
			header: dto.HeaderRequest{ApprovalGUID: "guid"},
			req:    newReq(nil),
			setup: func(d *testDeps) {
				d.apv.On("ValidateApproval", ctx, mock.Anything, "guid").Return(svcDtoWith(), errBoom).Once()
			},
			wantErr: true,
		},
		{
			name:   "ValidateApproval mengembalikan pesan Error -> validation exception",
			action: "I",
			header: dto.HeaderRequest{ApprovalGUID: "guid"},
			req:    newReq(nil),
			setup: func(d *testDeps) {
				d.apv.On("ValidateApproval", ctx, mock.Anything, "guid").Return(svcDtoWith(dto.Error), nil).Once()
			},
			wantResp:    false,
			wantMaxType: dto.Error,
			wantErr:     true,
		},
		{
			name:   "SendApproval error",
			action: "I",
			header: dto.HeaderRequest{},
			req:    newReq(nil),
			setup: func(d *testDeps) {
				d.apv.On("SendApproval", ctx, mock.Anything, "I", "Coverage", "Coverage", mock.Anything,
					mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(nil, dto.ServiceDto{}, errBoom).Once()
			},
			wantErr: true,
		},
		{
			name:   "repository.SetCoverage error",
			action: "I",
			header: dto.HeaderRequest{ApprovalGUID: "guid"},
			req:    newReq(nil),
			setup: func(d *testDeps) {
				d.apv.On("ValidateApproval", ctx, mock.Anything, "guid").Return(svcDtoWith(), nil).Once()
				d.repo.On("SetCoverage", ctx, mock.Anything).Return(errBoom).Once()
			},
			wantErr: true,
		},
		{
			name:   "GetCoverage (after) error",
			action: "I",
			header: dto.HeaderRequest{ApprovalGUID: "guid"},
			req:    newReq(nil),
			setup: func(d *testDeps) {
				d.apv.On("ValidateApproval", ctx, mock.Anything, "guid").Return(svcDtoWith(), nil).Once()
				d.repo.On("SetCoverage", ctx, mock.Anything).Return(nil).Once()
				d.repo.On("GetCoverage", ctx, "JKT", "12345").Return(nil, errBoom).Once()
			},
			wantErr: true,
		},
		{
			name:   "ProduceEvent error",
			action: "I",
			header: dto.HeaderRequest{ApprovalGUID: "guid"},
			req:    newReq(nil),
			setup: func(d *testDeps) {
				d.apv.On("ValidateApproval", ctx, mock.Anything, "guid").Return(svcDtoWith(), nil).Once()
				d.repo.On("SetCoverage", ctx, mock.Anything).Return(nil).Once()
				d.repo.On("GetCoverage", ctx, "JKT", "12345").Return(afterModel, nil).Once()
				d.sp.ExpectSendMessageAndFail(errBoom)
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newTestService(t)
			tt.setup(d)

			resp, svcDto, err := d.svc.SetCoverage(ctx, tt.header, tt.action, tt.req)

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			if tt.wantResp {
				assert.NotNil(t, resp)
			} else {
				assert.Nil(t, resp)
			}

			if !tt.wantErr || tt.wantMaxType == dto.Error {
				assert.NotNil(t, svcDto)
				assert.Equal(t, tt.wantMaxType, svcDto.GetMaxSvcMessageType())
			}
		})
	}
}

// =====================================================================
// ValidateWorkflow
// =====================================================================

func TestCoverageServiceImpl_ValidateWorkflow(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name        string
		header      dto.HeaderRequest
		setup       func(d *testDeps)
		wantMaxType dto.SvcMessageEnum
		wantErr     bool
	}{
		{
			name:        "tanpa approval guid -> NeedApproval",
			header:      dto.HeaderRequest{},
			setup:       func(d *testDeps) {},
			wantMaxType: dto.NeedApproval,
		},
		{
			name:   "approval guid valid -> tanpa pesan",
			header: dto.HeaderRequest{ApprovalGUID: "g"},
			setup: func(d *testDeps) {
				d.apv.On("ValidateApproval", ctx, mock.Anything, "g").Return(svcDtoWith(), nil).Once()
			},
			wantMaxType: noMsgType,
		},
		{
			name:   "approval guid tidak valid -> pesan Error diteruskan",
			header: dto.HeaderRequest{ApprovalGUID: "g"},
			setup: func(d *testDeps) {
				d.apv.On("ValidateApproval", ctx, mock.Anything, "g").Return(svcDtoWith(dto.Error), nil).Once()
			},
			wantMaxType: dto.Error,
		},
		{
			name:   "ValidateApproval mengembalikan error",
			header: dto.HeaderRequest{ApprovalGUID: "g"},
			setup: func(d *testDeps) {
				d.apv.On("ValidateApproval", ctx, mock.Anything, "g").Return(svcDtoWith(), errBoom).Once()
			},
			wantMaxType: noMsgType,
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newTestService(t)
			tt.setup(d)

			got, err := d.svc.ValidateWorkflow(ctx, tt.header, "I", &model.CoverageModel{CityCode: "JKT", ZipCode: "12345"})

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.NotNil(t, got)
			assert.Equal(t, tt.wantMaxType, got.GetMaxSvcMessageType())
		})
	}
}

// =====================================================================
// GetOperation
// =====================================================================

func TestCoverageServiceImpl_GetOperation(t *testing.T) {
	tests := []struct {
		name   string
		action string
		want   string
	}{
		{"prefix I", "I", "Create"},
		{"prefix I panjang", "Insert", "Create"},
		{"prefix U", "U", "Update"},
		{"prefix U panjang", "Update", "Update"},
		{"prefix D", "D", "Delete"},
		{"prefix D panjang", "Delete", "Delete"},
		{"action tidak dikenal", "X", ""},
		{"action kosong", "", ""},
		{"huruf kecil tidak dikenali", "i", ""},
	}

	s := &CoverageServiceImpl{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, s.GetOperation(tt.action))
		})
	}
}

// =====================================================================
// SendApproval
// =====================================================================

func TestCoverageServiceImpl_SendApproval(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name            string
		action          string
		description     string
		wantDescription string
		retErr          error
	}{
		{"create", "I", "Coverage JKT JKT", "Create Coverage JKT JKT", nil},
		{"update", "U", "Coverage JKT JKT", "Update Coverage JKT JKT", nil},
		{"delete", "D", "Coverage JKT JKT", "Delete Coverage JKT JKT", nil},
		{"error dari approval service diteruskan", "I", "x", "Create x", errBoom},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newTestService(t)
			in := &dto.ServiceDto{}
			d.apv.On("SendApproval", ctx, mock.Anything, tt.action, "Coverage", "Coverage", "OBJ-1",
				tt.wantDescription, "notes", "before", "after", in).
				Return(&approvalviewmodel.ApprovalObjectRsDetailViewModel{}, *in, tt.retErr).Once()

			_, _, err := d.svc.SendApproval(ctx, dto.HeaderRequest{}, tt.action, "Coverage", "OBJ-1",
				tt.description, "notes", "before", "after", in)

			assert.Equal(t, tt.retErr, err)
		})
	}
}

// =====================================================================
// ProduceEvent
// =====================================================================

func TestCoverageServiceImpl_ProduceEvent(t *testing.T) {
	tests := []struct {
		name       string
		objectType string
		action     string
		wantEvent  string
		wantOp     string
		failWith   error
	}{
		{"create workflow", "Workflow", "I", "Coverage.Workflow.Maintenance", "Create", nil},
		{"update workflow", "Workflow", "U", "Coverage.Workflow.Maintenance", "Update", nil},
		{"delete object lain", "Other", "D", "Coverage.Other.Maintenance", "Delete", nil},
		{"producer error", "Workflow", "I", "", "", errBoom},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newTestService(t)

			if tt.failWith != nil {
				d.sp.ExpectSendMessageAndFail(tt.failWith)
			} else {
				d.sp.ExpectSendMessageWithMessageCheckerFunctionAndSucceed(func(m *sarama.ProducerMessage) error {
					return checkPostMessage(m, tt.wantEvent, "Coverage."+tt.objectType, "OBJ-1", tt.wantOp)
				})
			}

			event, _, _, err := d.svc.ProduceEvent(context.Background(), dto.HeaderRequest{}, tt.objectType, "OBJ-1", tt.action, "data", "dataBefore")

			if tt.failWith != nil {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			// ProducePostEvent selalu mengembalikan event, termasuk saat kirim gagal.
			assert.NotNil(t, event)
		})
	}
}

// =====================================================================
// GetCoverages (definition.go)
// =====================================================================

func TestCoverageServiceImpl_GetCoverages(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name    string
		setup   func(d *testDeps)
		wantLen int
		wantErr bool
	}{
		{
			name: "sukses",
			setup: func(d *testDeps) {
				d.repo.On("GetCoverages", ctx, "JKT", "", "", 1, 10, "city", "asc").
					Return(&[]model.CoverageModel{{CityCode: "JKT", ZipCode: "12345"}}, &dto.PageInfo{}, nil).Once()
			},
			wantLen: 1,
		},
		{
			name: "repository error",
			setup: func(d *testDeps) {
				d.repo.On("GetCoverages", ctx, "JKT", "", "", 1, 10, "city", "asc").
					Return(nil, nil, errBoom).Once()
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newTestService(t)
			tt.setup(d)

			got, pi, err := d.svc.GetCoverages(ctx, "JKT", "", "", 1, 10, "city", "asc")

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, got)
				assert.Nil(t, pi)
				return
			}
			assert.NoError(t, err)
			assert.NotNil(t, pi)
			assert.Len(t, *got, tt.wantLen)
		})
	}
}

// =====================================================================
// NewCoverageService
// =====================================================================

func TestNewCoverageService(t *testing.T) {
	repo := repomocks.NewCoverageRepository(t)
	apv := approvalmocks.NewApprovalService(t)
	cfg := &bootstrap.Container{}
	var prod bootstrap.KafkaProducer

	svc := NewCoverageService(repo, apv, prod, cfg)

	assert.NotNil(t, svc)

	impl, ok := svc.(*CoverageServiceImpl)
	if assert.True(t, ok, "NewCoverageService harus mengembalikan *CoverageServiceImpl") {
		assert.Same(t, repo, impl.repository)
		assert.Same(t, apv, impl.apvSvc)
		assert.Same(t, cfg, impl.cfg)
	}
}
