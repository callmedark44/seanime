package extension_repo

import (
	"fmt"
	"seanime/internal/extension"
	"seanime/internal/plugin"
	"seanime/internal/util"
	"seanime/internal/util/filecache"
	"strings"
)

func getExtensionUserConfigBucketKey(extId string) string {
	return fmt.Sprintf("ext_user_config_%s", extId)
}

// passwordKeepSentinel is sent back by clients in place of a password-type
// value they did not change. The real secret never leaves the server.
const passwordKeepSentinel = "\u0001__seanime_keep_existing__"

func passwordFieldNames(uc *extension.UserConfig) map[string]bool {
	names := make(map[string]bool)
	if uc == nil {
		return names
	}
	for _, field := range uc.Fields {
		if field.Type == extension.ConfigFieldTypePassword {
			names[field.Name] = true
		}
	}
	return names
}

// redactSavedUserConfig returns a copy of saved with password-type values
// replaced by the keep sentinel, so secrets are never sent to clients.
func redactSavedUserConfig(uc *extension.UserConfig, saved *extension.SavedUserConfig) *extension.SavedUserConfig {
	if saved == nil {
		return nil
	}
	names := passwordFieldNames(uc)
	if len(names) == 0 {
		return saved
	}
	cp := *saved
	vals := make(map[string]string, len(saved.Values))
	for k, v := range saved.Values {
		if names[k] && v != "" {
			v = passwordKeepSentinel
		}
		vals[k] = v
	}
	cp.Values = vals
	return &cp
}

// RedactExtensionPasswords returns a copy of ext whose saved user config has
// password-type values redacted. The original (used by the plugin runtime)
// is untouched.
func RedactExtensionPasswords(ext *extension.Extension) *extension.Extension {
	if ext == nil || ext.SavedUserConfig == nil {
		return ext
	}
	cp := *ext
	cp.SavedUserConfig = redactSavedUserConfig(ext.UserConfig, ext.SavedUserConfig)
	return &cp
}

func (r *Repository) lookupUserConfig(id string) *extension.UserConfig {
	if ext, found := r.extensionBankRef.Get().Get(id); found {
		return ext.GetUserConfig()
	}
	if disabledExt, found := r.disabledExtensions.Get(id); found {
		return disabledExt.UserConfig
	}
	if isValidExtensionIDString(id) {
		if extFromFile, err := extractExtensionFromFile(r.externalExtensionFilepath(id)); err == nil && extFromFile != nil {
			return extFromFile.UserConfig
		}
	}
	return nil
}

var (
	ErrMissingUserConfig      = fmt.Errorf("extension: user config is missing")
	ErrIncompatibleUserConfig = fmt.Errorf("extension: user config is incompatible")
)

// loadUserConfig loads the user config for the given extension by getting it from the cache and modifying the payload.
// This should be called before loading the extension.
// If the user config is absent OR the current user config is outdated, it will return an error.
// When an error is returned, the extension will not be loaded and the user will be prompted to update the extension on the frontend.
func (r *Repository) loadUserConfig(ext *extension.Extension) (err error) {
	defer util.HandlePanicInModuleThen("extension_repo/loadUserConfig", func() {
		err = nil
	})

	// If the extension doesn't define a user config, skip this step
	if ext.UserConfig == nil {
		return nil
	}

	bucket := filecache.NewPermanentBucket(getExtensionUserConfigBucketKey(ext.ID))

	// Get the user config from the cache
	var savedConfig extension.SavedUserConfig
	found, _ := r.fileCacher.GetPerm(bucket, ext.ID, &savedConfig)

	// No user config found but the extension requires it
	if !found && ext.UserConfig.RequiresConfig {
		return ErrMissingUserConfig
	}

	// If the user config is outdated, return an error
	if found && savedConfig.Version != ext.UserConfig.Version {
		return ErrIncompatibleUserConfig
	}

	// Store the user config so it's accessible inside the VMs
	ext.SavedUserConfig = &savedConfig
	if ext.SavedUserConfig.Values == nil {
		ext.SavedUserConfig.Values = make(map[string]string)
	}
	ext.SavedUserConfig.Version = ext.UserConfig.Version

	if found {
		// Replace the placeholders in the payload with the saved values
		for _, field := range ext.UserConfig.Fields {
			savedValue, found := savedConfig.Values[field.Name]
			if !found {
				ext.Payload = strings.ReplaceAll(ext.Payload, fmt.Sprintf("{{%s}}", field.Name), field.Default)
				ext.SavedUserConfig.Values[field.Name] = field.Default // Update saved config
			} else {
				ext.Payload = strings.ReplaceAll(ext.Payload, fmt.Sprintf("{{%s}}", field.Name), savedValue)
				ext.SavedUserConfig.Values[field.Name] = savedValue // Update saved config
			}
		}
		return nil
	} else {
		// If the user config is missing but isn't required, replace the placeholders with the default values
		for _, field := range ext.UserConfig.Fields {
			ext.Payload = strings.ReplaceAll(ext.Payload, fmt.Sprintf("{{%s}}", field.Name), field.Default)
			ext.SavedUserConfig.Values[field.Name] = field.Default // Update saved config
		}
	}

	return nil
}

//////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

type ExtensionUserConfig struct {
	UserConfig      *extension.UserConfig      `json:"userConfig"`
	SavedUserConfig *extension.SavedUserConfig `json:"savedUserConfig"`
}

func (r *Repository) GetExtensionUserConfig(id string) (ret *ExtensionUserConfig) {
	ret = &ExtensionUserConfig{
		UserConfig:      nil,
		SavedUserConfig: nil,
	}

	defer util.HandlePanicInModuleThen("extension_repo/GetExtensionUserConfig", func() {})

	ret.UserConfig = r.lookupUserConfig(id)

	bucket := filecache.NewPermanentBucket(getExtensionUserConfigBucketKey(id))

	var savedConfig extension.SavedUserConfig
	found, _ := r.fileCacher.GetPerm(bucket, id, &savedConfig)

	if found {
		ret.SavedUserConfig = redactSavedUserConfig(ret.UserConfig, &savedConfig)
	}

	return
}

func (r *Repository) SaveExtensionUserConfig(id string, savedConfig *extension.SavedUserConfig) (err error) {
	defer util.HandlePanicInModuleWithError("extension_repo/SaveExtensionUserConfig", &err)

	// Restore password-type values the client sent back unchanged (sentinel).
	if savedConfig != nil {
		if savedConfig.Values == nil {
			savedConfig.Values = make(map[string]string)
		}
		if names := passwordFieldNames(r.lookupUserConfig(id)); len(names) > 0 {
			var existing extension.SavedUserConfig
			bucket := filecache.NewPermanentBucket(getExtensionUserConfigBucketKey(id))
			found, _ := r.fileCacher.GetPerm(bucket, id, &existing)
			for name := range names {
				if savedConfig.Values[name] == passwordKeepSentinel {
					if found {
						savedConfig.Values[name] = existing.Values[name]
					} else {
						savedConfig.Values[name] = ""
					}
				}
			}
		}
	}

	// Save the config
	bucket := filecache.NewPermanentBucket(getExtensionUserConfigBucketKey(id))
	err = r.fileCacher.SetPerm(bucket, id, savedConfig)
	if err != nil {
		return err
	}

	// If the extension is built-in, reload it
	builtinExt, isBuiltIn := r.builtinExtensions.Get(id)
	if isBuiltIn {
		r.reloadBuiltInExtension(builtinExt.Extension, builtinExt.provider)
		return nil
	}

	// Reload the extension
	r.reloadExtension(id)

	return nil
}

// This should be called when the extension is uninstalled
func (r *Repository) deleteExtensionUserConfig(id string) (err error) {
	defer util.HandlePanicInModuleWithError("extension_repo/deleteExtensionUserConfig", &err)

	// Delete the config
	bucket := filecache.NewPermanentBucket(getExtensionUserConfigBucketKey(id))
	err = r.fileCacher.RemovePerm(bucket.Name())
	if err != nil {
		return err
	}

	return nil
}

// This should be called when the extension is uninstalled
func (r *Repository) deletePluginData(id string) {
	defer util.HandlePanicInModuleThen("extension_repo/deletePluginData", func() {
	})

	plugin.GlobalAppContext.DropPluginData(id)
}
