package pdfmeta

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

type Metadata struct {
	Title, Author, Subject, Keywords string
}

func (m Metadata) Fields() map[string]string {
	return map[string]string{"Title": m.Title, "Author": m.Author, "Subject": m.Subject, "Keywords": m.Keywords}
}

func Keywords(key, accompaniment string) string {
	if key != "" && accompaniment != "" {
		return key + ", " + accompaniment
	}
	return key + accompaniment
}

func Configuration() *model.Configuration {
	// The standalone writer needs neither a user configuration directory nor fonts.
	conf, err := api.LoadConfiguration(api.ConfigurationOptions{Mode: api.ConfigurationModeStateless})
	if err != nil {
		conf = model.NewDefaultConfiguration()
	}
	conf.Offline = true
	conf.ValidationMode = model.ValidationRelaxed
	conf.WriteObjectStream = false
	return conf
}

// Plan is a validated, ready-to-write metadata update.
type Plan struct {
	Path         string
	PageCount    int
	BackupPath   string
	BackupExists bool
	NoChange     bool
	Compact      bool

	source   []byte
	ctx      *model.Context
	conf     *model.Configuration
	original os.FileInfo
	metadata Metadata
}

// Prepare validates a PDF and metadata without changing any files. Write uses
// the returned plan; a caller can report it and stop.
func Prepare(path string, metadata Metadata, compact bool) (*Plan, error) {
	original, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !original.Mode().IsRegular() {
		return nil, errors.New("only regular PDF files are supported; symbolic links are not followed")
	}
	if original.Mode().Perm()&0222 == 0 {
		return nil, errors.New("PDF is read-only")
	}
	source, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	conf := Configuration()
	ctx, err := api.ReadContext(context.Background(), bytes.NewReader(source), conf)
	if err != nil {
		if errors.Is(err, pdfcpu.ErrWrongPassword) || errors.Is(err, pdfcpu.ErrOwnerPasswordRequired) {
			return nil, errors.New("encrypted/password-protected PDFs are not supported")
		}
		return nil, fmt.Errorf("read PDF: %w", err)
	}
	if ctx.Encrypt != nil {
		return nil, errors.New("encrypted/password-protected PDFs are not supported")
	}
	if version := ctx.XRefTable.Version(); version < model.V14 || version > model.V17 {
		return nil, fmt.Errorf("unsupported PDF version %s; only versions 1.4 through 1.7 are supported", version)
	}
	if ctx.Read.Hybrid {
		return nil, errors.New("hybrid cross-reference PDFs are not supported")
	}
	if ctx.Read.RepairOffset != 0 {
		return nil, fmt.Errorf("cross-reference repair was required at offset %d; repaired PDFs are not supported", ctx.Read.RepairOffset)
	}
	// Check objects before validation too: a signature need not advertise SigFlags.
	for _, entry := range ctx.Table {
		if entry == nil || entry.Free {
			continue
		}
		if d, ok := entry.Object.(types.Dict); ok {
			if d["Type"] == types.Name("Sig") || d["Type"] == types.Name("DocTimeStamp") || d["FT"] == types.Name("Sig") {
				return nil, errors.New("signed PDFs and signature fields are not supported")
			}
		}
	}
	if err := api.ValidateContext(context.Background(), ctx); err != nil {
		return nil, fmt.Errorf("validate input PDF: %w", err)
	}
	if ctx.SignatureExist || ctx.AppendOnly || len(ctx.Signatures) > 0 || ctx.RootDict["Perms"] != nil {
		return nil, errors.New("signed PDFs and signature permissions are not supported")
	}
	// Switching cross-reference formats broke Apple readers in the prototype.
	ctx.WriteXRefStream = ctx.Read.UsingXRefStreams
	noChange := metadataMatches(ctx, metadata)
	if !noChange {
		if ctx.Info == nil {
			entry := model.NewXRefTableEntryGen0(types.NewDict())
			number := ctx.InsertNew(*entry)
			ctx.Info = types.NewIndirectRef(number, 0)
		}
		info, err := ctx.DereferenceDict(*ctx.Info)
		if err != nil {
			return nil, fmt.Errorf("read PDF Info dictionary: %w", err)
		}
		if info == nil {
			return nil, errors.New("PDF Info reference does not resolve to a dictionary")
		}
		for key, value := range metadata.Fields() {
			if value == "" {
				delete(info, key)
				continue
			}
			encoded, err := types.EscapedUTF16String(value)
			if err != nil {
				return nil, fmt.Errorf("encode %s: %w", key, err)
			}
			info[key] = types.StringLiteral(*encoded)
		}
	}

	backupPath := path + "_original"
	backupExists := false
	if info, err := os.Lstat(backupPath); err == nil {
		if !info.Mode().IsRegular() {
			return nil, errors.New("existing backup is not a regular file")
		}
		backupExists = true
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	return &Plan{
		Path:         path,
		PageCount:    ctx.PageCount,
		BackupPath:   backupPath,
		BackupExists: backupExists,
		NoChange:     noChange,
		Compact:      compact,
		source:       source,
		ctx:          ctx,
		conf:         conf,
		original:     original,
		metadata:     metadata,
	}, nil
}

// Write stages and validates an incremental update before replacing the source.
func Write(path string, metadata Metadata) error {
	plan, err := Prepare(path, metadata, false)
	if err != nil {
		return err
	}
	return plan.Write()
}

func (p *Plan) Write() error {
	if p.NoChange && !p.Compact {
		return nil
	}
	if p.Compact {
		return p.writeCompact()
	}
	return p.writeIncremental()
}

func (p *Plan) writeIncremental() error {
	temp, err := os.CreateTemp(filepath.Dir(p.Path), ".fn2fm-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary PDF: %w", err)
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	if _, err := temp.Write(p.source); err != nil {
		return fmt.Errorf("copy PDF: %w", err)
	}
	offset := int64(len(p.source))
	// A final %%EOF comment without a newline must not swallow the new object.
	if len(p.source) > 0 && p.source[len(p.source)-1] != '\n' && p.source[len(p.source)-1] != '\r' {
		if _, err := temp.WriteString("\n"); err != nil {
			return err
		}
		offset++
	}
	p.ctx.Write.Increment = true
	p.ctx.Write.Offset = offset
	p.ctx.Write.IncrementWithObjNr(p.ctx.Info.ObjectNumber.Value())
	if err := api.WriteIncr(context.Background(), p.ctx, temp, p.conf); err != nil {
		return fmt.Errorf("write PDF metadata: %w", err)
	}
	if err := temp.Sync(); err != nil {
		return fmt.Errorf("flush temporary PDF: %w", err)
	}
	// Close every handle before replacement, including on Windows.
	if err := temp.Close(); err != nil {
		return err
	}
	if err := validatePDFUpdate(temp.Name(), p.source, p.ctx.PageCount, p.metadata); err != nil {
		return err
	}
	if err := os.Chmod(temp.Name(), p.original.Mode().Perm()); err != nil {
		return fmt.Errorf("preserve file permissions: %w", err)
	}
	return replacePDFFile(p.Path, temp.Name(), p.source, p.original, os.Rename)
}

func (p *Plan) writeCompact() error {
	temp, err := os.CreateTemp(filepath.Dir(p.Path), ".fn2fm-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary PDF: %w", err)
	}
	defer os.Remove(temp.Name())
	defer temp.Close()

	if err := api.WriteContext(context.Background(), p.ctx, temp); err != nil {
		return fmt.Errorf("write compact PDF: %w", err)
	}
	if err := temp.Sync(); err != nil {
		return fmt.Errorf("flush temporary PDF: %w", err)
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := validateCompactUpdate(temp.Name(), p.ctx.PageCount, p.metadata); err != nil {
		return err
	}
	if err := os.Chmod(temp.Name(), p.original.Mode().Perm()); err != nil {
		return fmt.Errorf("preserve file permissions: %w", err)
	}
	return replacePDFFile(p.Path, temp.Name(), p.source, p.original, os.Rename)
}

func metadataMatches(ctx *model.Context, metadata Metadata) bool {
	want := metadata.Fields()
	if ctx.Info == nil {
		for _, value := range want {
			if value != "" {
				return false
			}
		}
		return true
	}
	info, err := ctx.DereferenceDict(*ctx.Info)
	if err != nil || info == nil {
		return false
	}
	for key, wantValue := range want {
		current := ""
		if value, ok := info[key]; ok {
			current, err = ctx.DereferenceText(value)
			if err != nil {
				return false
			}
		}
		if current != wantValue {
			return false
		}
	}
	return true
}

func validateCompactUpdate(path string, pages int, metadata Metadata) error {
	updated, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	ctx, err := api.ReadAndValidate(context.Background(), bytes.NewReader(updated), Configuration())
	if err != nil {
		return fmt.Errorf("validate compacted PDF: %w", err)
	}
	if ctx.PageCount != pages || !metadataMatches(ctx, metadata) {
		return errors.New("PDF verification failed: page count or metadata changed unexpectedly")
	}
	return nil
}

func validatePDFUpdate(path string, source []byte, pages int, metadata Metadata) error {
	updated, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.HasPrefix(updated, source) {
		return errors.New("PDF verification failed: original bytes changed")
	}
	ctx, err := api.ReadAndValidate(context.Background(), bytes.NewReader(updated), Configuration())
	if err != nil {
		return fmt.Errorf("validate updated PDF: %w", err)
	}
	if ctx.PageCount != pages || ctx.Info == nil {
		return errors.New("PDF verification failed: page count or metadata dictionary changed unexpectedly")
	}
	info, err := ctx.DereferenceDict(*ctx.Info)
	if err != nil {
		return err
	}
	for key, want := range metadata.Fields() {
		if want == "" && info[key] == nil {
			continue
		}
		got, err := ctx.DereferenceText(info[key])
		if err != nil || got != want || (want == "" && info[key] != nil) {
			return fmt.Errorf("PDF verification failed for %s", key)
		}
	}
	return nil
}

func unchangedPDF(path string, source []byte, original os.FileInfo) error {
	current, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !current.Mode().IsRegular() || !os.SameFile(current, original) || current.Mode() != original.Mode() {
		return errors.New("source PDF changed during processing; retry after closing other editors")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(data, source) {
		return errors.New("source PDF changed during processing; retry after closing other editors")
	}
	return nil
}

func replacePDFFile(path, temporary string, source []byte, original os.FileInfo, rename func(string, string) error) error {
	if err := unchangedPDF(path, source, original); err != nil {
		return err
	}
	if err := preservePDFBackup(path+"_original", source, original.Mode().Perm()); err != nil {
		return fmt.Errorf("preserve PDF backup: %w", err)
	}
	if err := unchangedPDF(path, source, original); err != nil {
		return err
	}
	// Never remove the destination first. A failed replacement leaves it in place.
	if err := rename(temporary, path); err != nil {
		return fmt.Errorf("replace PDF (original retained): %w", err)
	}
	return nil
}

func preservePDFBackup(path string, source []byte, mode os.FileMode) (err error) {
	backup, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		info, statErr := os.Lstat(path)
		if statErr != nil {
			return statErr
		}
		if !info.Mode().IsRegular() {
			return errors.New("existing backup is not a regular file")
		}
		return nil // Preserve the first backup, even after subsequent updates.
	}
	if err != nil {
		return err
	}
	defer func() {
		backup.Close()
		if err != nil {
			os.Remove(path)
		}
	}()
	if _, err = backup.Write(source); err != nil {
		return err
	}
	if err = backup.Chmod(mode); err != nil {
		return err
	}
	if err = backup.Sync(); err != nil {
		return err
	}
	return backup.Close()
}
