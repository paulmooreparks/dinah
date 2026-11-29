package workspaces

import "errors"

// MaxTemplatePackageBytes bounds encoded input independently of inflated limits.
const MaxTemplatePackageBytes = 128 << 20

// MaxTemplateContentsBytes separately bounds inflated and materialized contents.
const MaxTemplateContentsBytes = 128 << 20

type TemplateLimitError struct{ Code, Reason string }

func (e *TemplateLimitError) Error() string { return e.Reason }

// CheckTemplatePackageSize must run before copying or inspecting package input.
func CheckTemplatePackageSize(size int) error {
	if size > MaxTemplatePackageBytes {
		return &TemplateLimitError{Code: "encoded_package_limit", Reason: "The encoded template package exceeds 128 MiB. Reduce the package before retrying."}
	}
	return nil
}

func checkTemplateMaterializedSize(document int, folder *TemplateFolder) error {
	total := int64(document)
	if folder != nil {
		for _, file := range folder.Files {
			if file.Size < 0 {
				return errors.New("invalid template stock file size")
			}
			if file.Size > MaxTemplateContentsBytes-total {
				return templateContentsLimit()
			}
			total += file.Size
		}
	}
	return nil
}

func templateContentsLimit() error {
	return &TemplateLimitError{Code: "decoded_contents_limit", Reason: "The decoded template contents exceed 128 MiB. Reduce declared stock files or inflated archive contents before retrying."}
}
