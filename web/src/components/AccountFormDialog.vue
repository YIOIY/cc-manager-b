<template>
  <el-dialog
    :model-value="modelValue"
    width="760px"
    class="create-dialog account-create-dialog account-wizard"
    :close-on-click-modal="false"
    :close-on-press-escape="!busy"
    :show-close="!busy"
    :before-close="beforeClose"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <template #header>
      <div class="account-dialog-heading">
        <h2>
          {{ forceReauth ? t('onboard.title.reauth') : edit.id ? t('onboard.title.edit') : t('onboard.title.create') }}
        </h2>
      </div>
      <p v-if="forceReauth" class="account-dialog-sub">
        {{
          t(
            savedCredentials
              ? 'onboard.reauthSubSaved'
              : edit.vendor === 'agy'
                ? 'onboard.agyReauthSub'
                : edit.vendor === 'copilot'
                  ? 'onboard.copilotReauthSub'
                  : 'onboard.reauthSubFresh',
          )
        }}
      </p>
      <ol class="wizard-steps" :aria-label="t('onboard.stepsAria')">
        <li
          v-for="(label, index) in stepLabels"
          :key="label"
          :aria-current="displayStep === index + 1 ? 'step' : undefined"
          :class="{ 'is-complete': displayStep > index + 1 }"
        >
          <span
            ><CheckCircle2 v-if="displayStep > index + 1" :size="17" /><template v-else>{{ index + 1 }}</template></span
          >{{ label }}
        </li>
      </ol>
    </template>
    <ErrorNotice :error="notice" compact closable @close="notice = null" />
    <el-form label-position="top" class="account-form" @submit.prevent="step < 3 ? advance() : save()">
      <section v-show="step === 1" class="wizard-page" :aria-label="t('onboard.connectAria')">
        <el-form-item
          :id="fieldAnchors.connection"
          :label="t('onboard.onboardTo')"
          required
          :error="fieldErrors.platform_connection_id"
        >
          <el-select
            v-model="edit.platform_connection_id"
            clearable
            filterable
            :disabled="busy || linkedReauth"
            :placeholder="t('onboard.selectPlatform')"
            :aria-label="t('onboard.platformAria')"
            ><el-option
              v-for="c in connections"
              :key="c.id"
              :label="c.name || c.base_url"
              :value="c.id"
              :disabled="!c.enabled"
          /></el-select>
          <div v-if="linkedReauth || !enabledConnections.length" class="field-hint">
            {{ linkedReauth ? t('onboard.hintLinked', { name: linkedConnectionName }) : t('onboard.hintNoConnection') }}
          </div>
        </el-form-item>
        <el-form-item
          :id="fieldAnchors.registerLocation"
          :label="t('onboard.regionLabel')"
          required
          :error="fieldErrors.register_location"
        >
          <el-select
            v-model="edit.register_location"
            filterable
            :disabled="busy || linkedReauth"
            :placeholder="t('onboard.selectRegion')"
            :aria-label="t('onboard.regionAria')"
          >
            <el-option
              v-for="code in registerLocations"
              :key="code"
              :label="`${locationLabel(code)} (${code})`"
              :value="code"
            />
          </el-select>
          <div v-if="locationNeedsCustomProxy" class="field-hint">
            {{ t('onboard.hintRegionCustomProxy') }}
          </div>
        </el-form-item>
        <el-form-item
          :id="fieldAnchors.proxy"
          :label="t('onboard.proxyLabel')"
          :required="proxyRequired"
          :error="fieldErrors.proxy_id"
        >
          <OnboardingProxyPicker
            v-if="modelValue"
            :model-value="edit.proxy_id"
            :proxies="availableProxies"
            :disabled="saving || oauthBusy"
            @update:model-value="changeProxy"
            @created="proxyCreated"
            @busy="proxyBusy = $event"
            @dirty="proxyDirty = $event"
            @pending="proxyPending = $event"
          />
          <div v-if="savedCredentials && !edit.proxy_id" class="field-hint">
            {{ t('onboard.hintProxySaved') }}
          </div>
          <div v-if="edit.proxy_id && connected && !(linkedReauth && savedCredentials)" class="field-hint">
            {{ t('onboard.hintProxyChange') }}
          </div>
          <div v-if="linkedReauth && savedCredentials" class="field-hint">
            {{ t('onboard.hintProxyKeep') }}
          </div>
        </el-form-item>
        <p v-if="proxyChanged" class="wizard-inline-notice" role="status">
          {{ t('onboard.proxyChanged') }}
        </p>
        <template v-if="savedCredentials">
          <div class="wizard-connected">
            <CheckCircle2 :size="22" />
            <div>
              <strong>{{ edit.account }}</strong>
              <p>{{ linkedReauth ? t('onboard.syncWithSaved') : t('onboard.credSaved') }}</p>
              <p v-if="fieldErrors.expired" class="wizard-inline-notice" data-saved-expired role="alert">
                {{ fieldErrors.expired }}
              </p>
            </div>
            <el-button text data-reauthorize @click="startReauthorize">{{ t('onboard.reauthorize') }}</el-button>
          </div>
          <el-form-item
            v-if="linkedReauth && edit.vendor !== 'agy' && edit.vendor !== 'copilot'"
            :id="fieldAnchors.deviceIds"
            data-saved-devices
            :label="t('onboard.devices')"
            :class="fieldClass(fieldAnchors.deviceIds)"
            :error="fieldErrors.claude_device_ids_text"
            ><el-input
              v-model="edit.claude_device_ids_text"
              type="textarea"
              :rows="2"
              :placeholder="t('onboard.devicePlaceholder')"
            />
            <div class="field-hint">
              {{ t('onboard.deviceHintSaved') }}
            </div>
            <el-button text type="primary" @click="deviceImportOpen = !deviceImportOpen">{{
              t('onboard.importDevices')
            }}</el-button>
            <div v-if="deviceImportOpen" class="wizard-device-import">
              <el-input
                v-model="devicePaste"
                type="textarea"
                :rows="2"
                :placeholder="t('onboard.devicePastePlaceholder')"
              /><el-button :disabled="!devicePaste.trim()" @click="importDevices">{{
                t('onboard.extractDevices')
              }}</el-button>
            </div></el-form-item
          >
        </template>
        <template v-else>
          <el-form-item v-if="!edit.id" :label="t('onboard.vendorLabel')">
            <div class="vendor-row">
              <el-radio-group v-model="edit.vendor" :disabled="busy || !!oauthSessionId || source === 'oauth'">
                <el-radio value="claude">{{ t('onboard.vendorClaude') }}</el-radio>
                <el-radio value="agy">{{ t('onboard.vendorAgy') }}</el-radio>
                <el-radio value="copilot">{{ t('onboard.vendorCopilot') }}</el-radio>
              </el-radio-group>
              <el-button
                v-if="edit.vendor === 'agy'"
                type="primary"
                plain
                size="small"
                class="copilot-guide-entry-btn"
                data-agy-guide-btn
                @click="agyGuideOpen = true"
              >
                <BookOpen :size="14" />{{ t('onboard.agyGuideButton') }}
              </el-button>
              <el-button
                v-else-if="edit.vendor === 'copilot'"
                type="primary"
                plain
                size="small"
                class="copilot-guide-entry-btn"
                data-copilot-guide-btn
                @click="copilotGuideOpen = true"
              >
                <BookOpen :size="14" />{{ t('onboard.copilotGuideButton') }}
              </el-button>
              <el-button
                v-else
                type="primary"
                plain
                size="small"
                class="copilot-guide-entry-btn"
                data-claude-guide-btn
                @click="claudeGuideOpen = true"
              >
                <BookOpen :size="14" />{{ t('onboard.claudeGuideButton') }}
              </el-button>
            </div>
          </el-form-item>
          <div v-else class="copilot-guide-entry-row">
            <el-button
              v-if="edit.vendor === 'agy'"
              type="primary"
              plain
              size="small"
              class="copilot-guide-entry-btn"
              data-agy-guide-btn
              @click="agyGuideOpen = true"
            >
              <BookOpen :size="14" />{{ t('onboard.agyGuideButton') }}
            </el-button>
            <el-button
              v-else-if="edit.vendor === 'copilot'"
              type="primary"
              plain
              size="small"
              class="copilot-guide-entry-btn"
              data-copilot-guide-btn
              @click="copilotGuideOpen = true"
            >
              <BookOpen :size="14" />{{ t('onboard.copilotGuideButton') }}
            </el-button>
            <el-button
              v-else
              type="primary"
              plain
              size="small"
              class="copilot-guide-entry-btn"
              data-claude-guide-btn
              @click="claudeGuideOpen = true"
            >
              <BookOpen :size="14" />{{ t('onboard.claudeGuideButton') }}
            </el-button>
          </div>
          <AgyOAuthPanel
            v-if="modelValue && edit.vendor === 'agy'"
            :id="fieldAnchors.credentials"
            :key="'agy-' + oauthGeneration"
            :proxy-id="poolProxyReady ? edit.proxy_id : undefined"
            :account-id="edit.id"
            :email="edit.account"
            :initial-mode="agyMode"
            :manual-auth="edit.agy_auth_json"
            :disabled="saving || proxyBusy || !connectionReady"
            @busy="oauthBusy = $event"
            @session="setOAuthSession"
            @started="onAuthorizationStarted"
            @authorized="fillFromAgyOAuth"
            @manual-auth="fillFromAgyManual"
            @clear-manual="clearAgyManual"
            @mode-change="setAgyMode"
            @change-proxy="jumpTo(fieldAnchors.proxy)"
          />
          <CopilotOAuthPanel
            v-else-if="modelValue && edit.vendor === 'copilot'"
            :id="fieldAnchors.credentials"
            :key="'copilot-' + oauthGeneration"
            :proxy-id="poolProxyReady ? edit.proxy_id : undefined"
            :account-id="edit.id"
            :account="edit.account"
            :initial-mode="copilotMode"
            :manual-auth="edit.copilot_auth_json"
            :disabled="saving || proxyBusy || !connectionReady"
            @busy="oauthBusy = $event"
            @session="setOAuthSession"
            @started="onAuthorizationStarted"
            @authorized="fillFromCopilotOAuth"
            @manual-auth="fillFromCopilotManual"
            @clear-manual="clearCopilotManual"
            @mode-change="setCopilotMode"
            @change-proxy="jumpTo(fieldAnchors.proxy)"
          />
          <template v-else-if="modelValue">
            <div class="copilot-mode-switch" role="tablist" data-claude-mode-switch>
              <button
                type="button"
                role="tab"
                data-claude-mode="oauth"
                :aria-selected="claudeMode === 'oauth'"
                :class="['copilot-mode-tab', { 'is-active': claudeMode === 'oauth' }]"
                :disabled="busy"
                @click="setClaudeMode('oauth')"
              >
                {{ t('onboard.claudeModeOneClick') }}
              </button>
              <button
                type="button"
                role="tab"
                data-claude-mode="manual"
                :aria-selected="claudeMode === 'manual'"
                :class="['copilot-mode-tab', { 'is-active': claudeMode === 'manual' }]"
                :disabled="busy"
                @click="setClaudeMode('manual')"
              >
                {{ t('onboard.claudeModeManual') }}
              </button>
            </div>
            <ClaudeOAuthPanel
              v-if="claudeMode === 'oauth'"
              :key="oauthGeneration"
              :proxy-id="edit.proxy_id"
              :reauthorizing="canReuseCredentialFields"
              :saved-account-id="savedProxyAccountId"
              :account-id="edit.id"
              :email="edit.account"
              :session-id="oauthSessionId"
              @session="setOAuthSession"
              :disabled="saving || proxyBusy || !connectionReady || !proxyReady"
              :summary="oauthSummary"
              @started="onAuthorizationStarted"
              @busy="oauthBusy = $event"
              @authorized="fillFromOAuth"
              @change-proxy="jumpTo(fieldAnchors.proxy)"
            />
            <div v-else :id="fieldAnchors.credentials" class="copilot-oauth-panel claude-manual-panel">
              <div v-if="source === 'import'" class="oauth-done" data-claude-manual-done>
                <span class="oauth-done-mark"><CheckCircle2 :size="20" /></span>
                <div class="oauth-done-body">
                  <div class="oauth-done-title">
                    <strong>{{ t('onboard.claudeManualConnected') }}</strong>
                    <span class="oauth-done-email">{{ edit.account || edit.credential_email }}</span>
                  </div>
                  <p class="oauth-done-meta">
                    <span>{{ t('onboard.importNext') }}</span>
                  </p>
                </div>
                <el-button text :disabled="busy" data-claude-manual-clear @click="clearClaudeManual">{{
                  t('onboard.claudeManualClear')
                }}</el-button>
              </div>
              <div v-else class="copilot-manual-form">
                <div class="copilot-manual-toolbar">
                  <input
                    ref="claudeFileInput"
                    type="file"
                    accept=".json,application/json"
                    class="copilot-file-input"
                    data-claude-file-input
                    @change="onClaudeFileSelected"
                  />
                  <el-button size="small" :disabled="busy" @click="claudeFileInput?.click()">
                    <Upload :size="14" />{{ t('onboard.claudeUploadJson') }}
                  </el-button>
                  <a
                    class="copilot-download-inline"
                    href="/downloads/claude_oauth.py"
                    download="claude_oauth.py"
                    data-claude-panel-download
                  >
                    <Download :size="14" />{{ t('onboard.claudeDownloadScript') }}
                  </a>
                </div>
                <el-input
                  v-model="credentialPaste"
                  data-import-input
                  type="textarea"
                  :rows="4"
                  :disabled="busy"
                  :placeholder="t('onboard.credentialPaste')"
                  autocomplete="off"
                  spellcheck="false"
                />
                <div class="copilot-manual-actions">
                  <el-button
                    type="primary"
                    data-import
                    :disabled="busy || !credentialPaste.trim()"
                    @click="importClaudePaste"
                    >{{ t('onboard.parseAndFill') }}</el-button
                  >
                </div>
                <p class="field-hint">{{ t('onboard.importHint') }}</p>
              </div>
            </div>
          </template>
          <div v-if="oauthBlocker || (connected && !edit.id)" class="wizard-connection-actions">
            <button
              v-if="oauthBlocker"
              type="button"
              class="wizard-blocker"
              data-oauth-blocker
              @click="jumpTo(oauthBlocker.anchor)"
            >
              <AlertCircle :size="14" />{{ t('onboard.cannotLogin', { reason: oauthBlocker.text }) }}
            </button>
            <el-button
              v-if="connected && !edit.id"
              data-change-account
              text
              type="primary"
              :disabled="busy"
              @click="changeAccount"
              >{{ t('onboard.changeAccount') }}</el-button
            >
          </div>
        </template>
      </section>
      <section
        v-if="step === 2 && linkedReauth && edit.vendor !== 'agy' && edit.vendor !== 'copilot'"
        class="wizard-page"
        :aria-label="t('onboard.reauthDevicesAria')"
        data-reauth-devices
      >
        <div class="wizard-connected">
          <CheckCircle2 :size="22" />
          <div>
            <strong>{{ edit.account || edit.credential_email || t('onboard.connected') }}</strong>
            <p>
              {{ canReuseCredentialFields ? t('onboard.reauthDeviceHintReuse') : t('onboard.reauthDeviceHintEmpty') }}
            </p>
          </div>
        </div>
        <el-form-item
          :id="fieldAnchors.deviceIds"
          :label="t('onboard.devices')"
          :class="fieldClass(fieldAnchors.deviceIds)"
          :error="fieldErrors.claude_device_ids_text"
          ><el-input
            v-model="edit.claude_device_ids_text"
            type="textarea"
            :rows="2"
            :placeholder="t('onboard.devicePlaceholder')"
          />
          <div class="field-hint">
            {{ canReuseCredentialFields ? t('onboard.deviceHintReuse') : t('onboard.deviceHintOptional') }}
          </div>
          <el-button text type="primary" @click="deviceImportOpen = !deviceImportOpen">{{
            t('onboard.importDevices')
          }}</el-button>
          <div v-if="deviceImportOpen" class="wizard-device-import">
            <el-input
              v-model="devicePaste"
              type="textarea"
              :rows="2"
              :placeholder="t('onboard.devicePastePlaceholder')"
            /><el-button :disabled="!devicePaste.trim()" @click="importDevices">{{
              t('onboard.extractDevices')
            }}</el-button>
          </div></el-form-item
        >
        <details
          :id="fieldAnchors.credentials"
          class="credential-manual"
          :open="credentialDetailsOpen"
          @toggle="credentialDetailsOpen = ($event.target as HTMLDetailsElement).open"
        >
          <summary>
            <ShieldCheck :size="15" />{{ t('onboard.advancedCred')
            }}<span class="field-hint">{{ t('onboard.hideSecrets') }}</span>
          </summary>
          <p v-if="canReuseCredentialFields" class="field-hint">
            {{ t('onboard.credReuseHint') }}
          </p>
          <div v-if="credentialDetailsOpen" class="form-grid two credential-grid">
            <el-form-item
              v-for="field in visibleCredentialInputs"
              :id="'credential-field-' + field.key"
              :key="field.key"
              :required="
                field.required &&
                !(
                  canReuseCredentialFields &&
                  ['account_uuid', 'organization_name', 'credential_proxy_url'].includes(field.key)
                )
              "
              :error="fieldErrors[field.key]"
              ><template #label
                ><span class="credential-field-label"
                  >{{ field.label }}<code>{{ field.code }}</code></span
                ></template
              ><el-input
                v-model="edit[field.key]"
                :type="field.secret ? 'password' : 'text'"
                :show-password="field.secret"
                :placeholder="field.placeholder"
                autocomplete="off"
            /></el-form-item>
          </div>
        </details>
      </section>
      <section v-if="step === 2 && !linkedReauth" class="wizard-page" :aria-label="t('onboard.profileAria')">
        <AccountCompletionChecklist compact :items="checklist" :warnings="oauthWarnings" @jump="jumpTo" />
        <div class="form-grid two">
          <el-form-item
            v-if="showProfile('account')"
            :id="fieldAnchors.account"
            :label="edit.vendor === 'copilot' ? t('onboard.copilotAccountLabel') : t('onboard.accountEmail')"
            required
            :error="fieldErrors.account"
            ><el-input
              v-model="edit.account"
              :disabled="
                !!edit.id ||
                (edit.vendor !== 'copilot' && !!oauthSummary?.email) ||
                !!(edit.agy_auth_json && edit.agy_auth_json.id_token_email)
              "
              :placeholder="edit.vendor === 'copilot' ? t('onboard.copilotAccountPlaceholder') : 'name@example.com'"
            />
            <div v-if="source === 'oauth'" class="field-hint">{{ t('onboard.changeOAuthAccount') }}</div></el-form-item
          >
          <el-form-item
            v-if="showProfile('plan')"
            :id="fieldAnchors.plan"
            :label="t('onboard.plan')"
            required
            :error="fieldErrors.plan"
            ><el-select
              v-model="edit.plan"
              :placeholder="t('onboard.selectPlan')"
              filterable
              :loading="plansLoading"
              :disabled="plansLoading || (!plans.length && !edit.plan)"
            >
              <el-option v-for="p in plans" :key="p.value" :label="p.label" :value="p.value" />
            </el-select>
            <div v-if="plansNotice" class="field-hint">{{ t('onboard.plansLoadFailed') }}</div>
            <div v-else-if="!plansLoading && connectionReady && !plans.length" class="field-hint">
              {{ t('onboard.plansEmpty') }}
            </div></el-form-item
          >
          <el-form-item
            v-if="showProfile('register_time')"
            :id="fieldAnchors.registerTime"
            :label="t('onboard.registerDate')"
            required
            :error="fieldErrors.register_time"
            ><el-date-picker
              v-model="edit.register_time"
              value-format="YYYY-MM-DD"
              :placeholder="t('onboard.pickRegisterDate')"
          /></el-form-item>
        </div>
        <el-form-item
          v-if="edit.vendor !== 'agy'"
          :id="fieldAnchors.password"
          :label="t('onboard.deliveryPassword')"
          :required="!edit.password_configured"
          :class="fieldClass(fieldAnchors.password)"
          :error="fieldErrors.password"
          ><el-input
            v-model="edit.password"
            type="password"
            show-password
            autocomplete="new-password"
            :placeholder="edit.password_configured ? t('onboard.passwordKeep') : t('onboard.passwordEnter')"
          />
          <div class="field-hint">
            {{ edit.vendor === 'copilot' ? t('onboard.copilotPasswordHint') : t('onboard.passwordHint') }}
          </div></el-form-item
        >
        <div class="form-grid two">
          <el-form-item
            v-for="field in subscriptionDates"
            :id="field.anchor"
            :key="field.key"
            :label="field.label"
            required
            :class="fieldClass(field.anchor)"
            :error="fieldErrors[field.key]"
            ><el-date-picker v-model="edit[field.key]" value-format="YYYY-MM-DD" :placeholder="t('onboard.pickDate')"
          /></el-form-item>
        </div>
        <el-form-item
          v-if="edit.vendor !== 'agy' && edit.vendor !== 'copilot' && !savedCredentials"
          :id="fieldAnchors.deviceIds"
          :label="t('onboard.devices')"
          :class="fieldClass(fieldAnchors.deviceIds)"
          :error="fieldErrors.claude_device_ids_text"
          ><el-input
            v-model="edit.claude_device_ids_text"
            type="textarea"
            :rows="2"
            :placeholder="t('onboard.devicePlaceholder')"
          />
          <div class="field-hint">
            {{ t('onboard.deviceHintOptional') }}
          </div>
          <el-button text type="primary" @click="deviceImportOpen = !deviceImportOpen">{{
            t('onboard.importDevices')
          }}</el-button>
          <div v-if="deviceImportOpen" class="wizard-device-import">
            <el-input
              v-model="devicePaste"
              type="textarea"
              :rows="2"
              :placeholder="t('onboard.devicePastePlaceholder')"
            /><el-button :disabled="!devicePaste.trim()" @click="importDevices">{{
              t('onboard.extractDevices')
            }}</el-button>
          </div></el-form-item
        >
        <details class="wizard-known">
          <summary>{{ t('onboard.knownSummary') }}</summary>
          <dl class="wizard-facts">
            <dt>{{ t('onboard.factAccount') }}</dt>
            <dd>{{ edit.account || t('onboard.pendingFill') }} · {{ knownSource('account') }}</dd>
            <dt>{{ t('onboard.factPlan') }}</dt>
            <dd>{{ planLabel || t('onboard.pendingFill') }} · {{ knownSource('plan') }}</dd>
            <dt>{{ t('onboard.factRegister') }}</dt>
            <dd>{{ edit.register_time || t('onboard.pendingFill') }} · {{ knownSource('register_time') }}</dd>
            <dt>{{ t('onboard.factRegion') }}</dt>
            <dd>
              {{
                edit.register_location
                  ? `${locationLabel(edit.register_location)} (${edit.register_location})`
                  : t('onboard.pendingFill')
              }}
            </dd>
            <dt>{{ t('onboard.factPlatform') }}</dt>
            <dd>{{ selectedConnectionName }}</dd>
            <dt>{{ t('onboard.factProxy') }}</dt>
            <dd>{{ selectedProxyName }}</dd>
          </dl>
          <el-button text type="primary" @click="editKnownFields = !editKnownFields">{{
            editKnownFields ? t('onboard.collapseKnown') : t('onboard.editProfile')
          }}</el-button
          ><el-button text @click="backToConnection">{{ t('onboard.changePlatformProxy') }}</el-button>
        </details>
        <details
          v-if="edit.vendor !== 'agy' && edit.vendor !== 'copilot' && !savedCredentials"
          :id="fieldAnchors.credentials"
          class="credential-manual"
          :open="credentialDetailsOpen"
          @toggle="credentialDetailsOpen = ($event.target as HTMLDetailsElement).open"
        >
          <summary>
            <ShieldCheck :size="15" />{{ t('onboard.advancedCred')
            }}<span class="field-hint">{{ t('onboard.hideSecrets') }}</span>
          </summary>
          <div v-if="credentialDetailsOpen" class="form-grid two credential-grid">
            <el-form-item
              v-for="field in visibleCredentialInputs"
              :id="'credential-field-' + field.key"
              :key="field.key"
              :required="field.required"
              :error="fieldErrors[field.key]"
              ><template #label
                ><span class="credential-field-label"
                  >{{ field.label }}<code>{{ field.code }}</code></span
                ></template
              ><el-input
                v-model="edit[field.key]"
                :type="field.secret ? 'password' : 'text'"
                :show-password="field.secret"
                :placeholder="field.placeholder"
                autocomplete="off"
            /></el-form-item>
          </div>
        </details>
        <el-form-item
          v-if="edit.vendor === 'copilot'"
          data-copilot-remark
          :label="t('components.accountOptional.remark')"
          ><el-input
            v-model="edit.remark"
            type="textarea"
            :rows="2"
            :placeholder="t('components.accountOptional.remarkPlaceholder')"
        /></el-form-item>
        <AccountOptionalFields v-else v-model="edit" :vendor="edit.vendor === 'agy' ? 'agy' : 'claude'" />
      </section>
      <section
        v-if="submitted"
        data-submitted
        class="wizard-page wizard-success"
        :aria-label="t('onboard.submittedAria')"
      >
        <div class="wizard-connected">
          <CheckCircle2 :size="24" />
          <div>
            <strong>{{ t('onboard.submittedTitle', { account: edit.account }) }}</strong>
            <p>
              {{ t('onboard.submittedBody', { platform: selectedConnectionName }) }}
            </p>
          </div>
        </div>
      </section>
      <section v-else-if="step === 3" data-review class="wizard-page" :aria-label="t('onboard.reviewAria')">
        <div class="wizard-connected">
          <CheckCircle2 :size="24" />
          <div>
            <strong>{{
              linkedReauth
                ? pushFailed
                  ? t('onboard.reviewSyncFailed')
                  : t('onboard.reviewCredReady')
                : t('onboard.reviewReady')
            }}</strong>
            <p>
              {{
                linkedReauth
                  ? pushFailed
                    ? t('onboard.reviewRetryHint')
                    : savedCredentials
                      ? t('onboard.reviewPushSaved')
                      : t('onboard.reviewPushUpdate')
                  : t('onboard.reviewSubmit')
              }}
            </p>
          </div>
        </div>
        <dl class="wizard-facts wizard-review">
          <dt>{{ t('onboard.factAccount') }}</dt>
          <dd>{{ edit.account }}</dd>
          <template v-if="!linkedReauth">
            <dt>{{ t('onboard.factPlan') }}</dt>
            <dd>{{ planLabel }}</dd>
            <dt>{{ t('onboard.subscriptionPeriod') }}</dt>
            <dd>{{ edit.plan_start_time }} {{ t('common.to') }} {{ edit.plan_end_time }}</dd>
            <dt>{{ t('onboard.factRegister') }}</dt>
            <dd>{{ edit.register_time }}</dd>
            <dt>{{ t('onboard.factRegion') }}</dt>
            <dd>
              {{
                edit.register_location
                  ? `${locationLabel(edit.register_location)} (${edit.register_location})`
                  : t('onboard.pendingFill')
              }}
            </dd>
          </template>
          <dt>{{ t('onboard.factPlatform') }}</dt>
          <dd>{{ linkedReauth ? linkedConnectionName : selectedConnectionName }}</dd>
          <dt>{{ t('onboard.selectedProxy') }}</dt>
          <dd>{{ selectedProxyName }}</dd>
          <dt>{{ t(linkedReauth || edit.vendor === 'agy' ? 'onboard.credOnly' : 'onboard.credAndPassword') }}</dt>
          <dd>
            {{
              savedCredentials
                ? t('onboard.keepSavedCred')
                : edit.vendor === 'agy' && edit.agy_auth_json
                  ? edit.agy_auth_json.id_token_email
                    ? t('onboard.agyManualReadyCLI', { email: edit.agy_auth_json.id_token_email })
                    : t('onboard.agyManualReadyRT')
                  : edit.vendor === 'agy'
                    ? t('onboard.agyCredentialsReady')
                    : edit.vendor === 'copilot' && edit.copilot_auth_json
                      ? t('onboard.copilotManualReady', {
                          login: edit.copilot_auth_json.expected_login,
                          plan: edit.copilot_auth_json.expected_plan,
                        })
                      : edit.vendor === 'copilot'
                        ? t('onboard.copilotCredentialsReady')
                        : t('onboard.filledHidden')
            }}
          </dd>
          <template v-if="edit.vendor !== 'agy' && edit.vendor !== 'copilot'">
            <dt>{{ t('onboard.devices') }}</dt>
            <dd>
              {{
                edit.claude_device_ids_text?.trim()
                  ? savedCredentials
                    ? t('onboard.deviceFilledNow')
                    : t('onboard.deviceFilled')
                  : savedCredentials || canReuseCredentialFields
                    ? t('onboard.deviceAuto')
                    : t('onboard.deviceAutoOnSubmit')
              }}
            </dd>
          </template>
        </dl>
        <p class="field-hint">
          {{ linkedReauth ? t('onboard.reauthSuccessHint') : t('onboard.submitSuccessHint') }}
        </p>
      </section>
    </el-form>
    <template #footer
      ><div v-if="submitted" class="wizard-footer wizard-footer-done">
        <el-button data-finish @click="finish">{{ t('common.finish') }}</el-button>
        <el-button data-add-another type="primary" @click="addAnother">{{ t('onboard.addAnother') }}</el-button>
      </div>
      <div v-else class="wizard-footer">
        <div class="create-dialog-actions">
          <el-button data-cancel :disabled="busy" @click="requestClose">{{ t('common.cancel') }}</el-button
          ><el-button v-if="step > 1" data-back :disabled="busy" @click="goBack">{{ t('common.back') }}</el-button
          ><el-button
            v-if="linkedReauth && (step === 3 || savedCredentials)"
            data-reauthorize
            text
            :disabled="busy"
            @click="startReauthorize"
            >{{ t('onboard.reauthorize') }}</el-button
          >
        </div>
        <el-button
          v-if="step < 3"
          data-next
          type="primary"
          :disabled="busy || (step === 1 && !connected)"
          @click="advance"
          >{{
            linkedReauth ||
            (step === 1 && edit.vendor !== 'agy' && edit.vendor !== 'copilot' && connected && !missingFields.length) ||
            step > 1
              ? t('onboard.continueReview')
              : t('onboard.continueProfile')
          }}</el-button
        ><el-button
          v-else
          data-submit
          type="primary"
          :loading="saving"
          :disabled="oauthBusy || proxyBusy || pushBlocked || submitRetryAfter > 0"
          @click="save"
          >{{ submitLabel }}</el-button
        >
      </div></template
    >
  </el-dialog>
  <AgyGuideDialog v-model="agyGuideOpen" />
  <CopilotGuideDialog v-model="copilotGuideOpen" />
  <ClaudeGuideDialog v-model="claudeGuideOpen" />
</template>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
import { ShieldCheck, CheckCircle2, BookOpen, AlertCircle, Download, Upload } from 'lucide-vue-next'
import { useAccountOnboarding, type AccountOnboardingProps } from '../composables/useAccountOnboarding'
import { errorMessage } from '../api'
import type { OnboardResult, ReauthorizeResult } from '../types/api'
import ClaudeOAuthPanel from './ClaudeOAuthPanel.vue'
import ClaudeGuideDialog from './ClaudeGuideDialog.vue'
import AgyOAuthPanel from './AgyOAuthPanel.vue'
import AgyGuideDialog from './AgyGuideDialog.vue'
import CopilotOAuthPanel from './CopilotOAuthPanel.vue'
import CopilotGuideDialog from './CopilotGuideDialog.vue'
import AccountCompletionChecklist from './AccountCompletionChecklist.vue'
import OnboardingProxyPicker from './OnboardingProxyPicker.vue'
import AccountOptionalFields from './AccountOptionalFields.vue'
import ErrorNotice from './ErrorNotice.vue'
import { locationLabel } from '../model/platform-card'
import { REGISTER_LOCATIONS } from '../model/register-location'

const registerLocations = REGISTER_LOCATIONS
const props = defineProps<AccountOnboardingProps>()
const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  saved: [result: OnboardResult]
  submitted: [result: OnboardResult]
  reauthorized: [result: ReauthorizeResult]
  'proxy-created': []
}>()
const forceReauth = computed(() => !!props.forceReauth)
const {
  stepLabels,
  submitted,
  oauthBlocker,
  finish,
  addAnother,
  step,
  displayStep,
  linkedReauth,
  linkedConnectionName,
  edit,
  source,
  agyMode,
  agyGuideOpen,
  copilotMode,
  copilotGuideOpen,
  claudeMode,
  claudeGuideOpen,
  credentialPaste,
  notice,
  fieldErrors,
  oauthBusy,
  proxyBusy,
  proxyDirty,
  proxyPending,
  saving,
  busy,
  oauthGeneration,
  oauthSessionId,
  setOAuthSession,
  pushBlocked,
  submitRetryAfter,
  proxyChanged,
  pushFailed,
  submitLabel,
  availableProxies,
  savedCredentials,
  connected,
  connectionReady,
  proxyRequired,
  poolProxyReady,
  proxyReady,
  locationNeedsCustomProxy,
  canReuseCredentialFields,
  savedProxyAccountId,
  selectedConnectionName,
  selectedProxyName,
  planLabel,
  oauthSummary,
  oauthWarnings,
  editKnownFields,
  credentialDetailsOpen,
  deviceImportOpen,
  devicePaste,
  checklist,
  missingFields,
  visibleCredentialInputs,
  subscriptionDates,
  enabledConnections,
  fieldAnchors,
  plans,
  plansLoading,
  plansNotice,
  showProfile,
  knownSource,
  fieldClass,
  fillFromOAuth,
  fillFromAgyOAuth,
  fillFromAgyManual,
  clearAgyManual,
  setAgyMode,
  fillFromCopilotOAuth,
  fillFromCopilotManual,
  clearCopilotManual,
  setCopilotMode,
  onAuthorizationStarted,
  proxyCreated,
  changeProxy,
  startReauthorize,
  changeAccount,
  fillFromPaste,
  setClaudeMode,
  clearClaudeManual,
  importDevices,
  jumpTo,
  goBack,
  backToConnection,
  advance,
  save,
  requestClose,
  beforeClose,
} = useAccountOnboarding(props, emit)

const claudeFileInput = ref<HTMLInputElement | null>(null)
// Only apply a pending file read while it is still the current import.
let claudeFileRead = 0
watch([() => props.modelValue, claudeMode, () => edit.value.vendor], () => claudeFileRead++)
function importClaudePaste() {
  claudeFileRead++
  return fillFromPaste()
}
async function onClaudeFileSelected(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  const read = ++claudeFileRead
  let text: string
  try {
    text = await file.text()
  } catch (e) {
    if (read === claudeFileRead) notice.value = new Error(errorMessage(e))
    return
  }
  if (read !== claudeFileRead || !props.modelValue || claudeMode.value !== 'manual') return
  credentialPaste.value = text
  await fillFromPaste()
}
</script>
<style src="../styles/account-onboarding.css"></style>
