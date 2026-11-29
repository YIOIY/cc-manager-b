<template>
  <div class="login">
    <div class="login-panel">
      <div class="login-card">
        <div class="login-card-top">
          <div class="brand">
            <span class="brand-mark"><KeyRound :size="15" /></span><span class="brand-word">CCMAX <b>MANAGER</b></span>
          </div>
          <div class="login-locale">
            <LocaleSwitcher />
          </div>
        </div>
        <h1>{{ t('login.title') }}</h1>
        <p class="login-subtitle">{{ t('login.subtitle') }}</p>
        <el-form class="login-form" label-position="top" @submit.prevent="submit">
          <el-form-item :label="t('login.username')">
            <el-input v-model="form.username" autocomplete="username" :placeholder="t('login.placeholderUsername')">
              <template #prefix><UsersRound :size="16" /></template>
            </el-input>
          </el-form-item>
          <el-form-item :label="t('login.password')">
            <el-input
              v-model="form.password"
              type="password"
              show-password
              autocomplete="current-password"
              :placeholder="t('login.placeholderPassword')"
            >
              <template #prefix><KeyRound :size="16" /></template>
            </el-input>
          </el-form-item>
          <el-form-item :label="t('login.captcha')">
            <div class="login-captcha">
              <el-input
                v-model="form.captcha"
                autocomplete="off"
                maxlength="8"
                :placeholder="t('login.placeholderCaptcha')"
                @keyup.enter="submit"
              >
                <template #prefix><ShieldCheck :size="16" /></template>
              </el-input>
              <button
                type="button"
                class="login-captcha-image"
                :disabled="captchaLoading"
                :title="t('login.refreshCaptcha')"
                :aria-label="t('login.refreshCaptcha')"
                @click="refreshCaptcha"
              >
                <img v-if="captchaImage" :src="captchaImage" :alt="t('login.captchaAlt')" />
                <span v-else>{{ captchaLoading ? t('login.captchaLoading') : t('login.captchaFetch') }}</span>
              </button>
            </div>
          </el-form-item>
          <el-alert v-if="error" :title="error" type="error" :closable="false" />
          <el-button native-type="submit" type="primary" class="wfull" :loading="busy">
            <span>{{ busy ? t('login.submitting') : t('login.submit') }}</span>
          </el-button>
        </el-form>
        <div class="login-footer">CCMAX MANAGER</div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { KeyRound, ShieldCheck, UsersRound } from 'lucide-vue-next'
import { useRoute, useRouter } from 'vue-router'
import { api, errorMessage } from '../api'
import { useSession } from '../composables/useSession'
import { firstAllowedRoute } from '../router'
import LocaleSwitcher from '../components/LocaleSwitcher.vue'

const { t } = useI18n()
const { login, can } = useSession()
const route = useRoute()
const router = useRouter()
const form = reactive({ username: '', password: '', captcha: '' })
const busy = ref(false)
const error = ref('')
const captchaId = ref('')
const captchaImage = ref('')
const captchaLoading = ref(false)

async function refreshCaptcha() {
  if (captchaLoading.value) return
  captchaLoading.value = true
  try {
    const r = await api<{ captcha_id: string; image: string }>('/auth/captcha')
    captchaId.value = r.data.captcha_id
    captchaImage.value = r.data.image
    form.captcha = ''
  } catch (e) {
    error.value = errorMessage(e, t('login.captchaLoadFailed'))
  } finally {
    captchaLoading.value = false
  }
}

async function submit() {
  if (busy.value) return
  if (!form.captcha.trim() || !captchaId.value) {
    error.value = t('login.captchaRequired')
    if (!captchaId.value) await refreshCaptcha()
    return
  }
  busy.value = true
  error.value = ''
  try {
    await login(form.username.trim(), form.password, captchaId.value, form.captcha.trim())
    form.password = ''
    form.captcha = ''
    const target = firstAllowedRoute()
    if (route.meta.permission && !can(route.meta.permission)) await router.replace({ name: target })
  } catch (e) {
    error.value = errorMessage(e, t('login.loginFailed'))
    await refreshCaptcha()
  } finally {
    busy.value = false
  }
}

onMounted(() => {
  void refreshCaptcha()
})
</script>

<style>
.login {
  min-height: 100vh;
  display: grid;
  place-items: center;
  background: #f5f6f8;
}

.login-panel {
  width: min(420px, calc(100vw - 32px));
}

.login-card {
  background: #fff;
  border: 1px solid #e5e6e8;
  border-radius: 12px;
  padding: 36px 32px 28px;
  box-shadow: 0 4px 14px rgba(28, 31, 35, 0.06);
  animation: login-card-in 0.35s ease both;
}

.login-card-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.login-locale {
  flex-shrink: 0;
  color: #6b7075;
}

.login-card h1 {
  margin: 8px 0 6px;
  font-size: 24px;
  font-weight: 700;
  letter-spacing: -0.02em;
  color: #1c1f23;
}

.login-subtitle {
  margin: 0 0 24px;
  color: #6b7075;
  font-size: 13px;
  line-height: 1.6;
}

.login-card .login-form {
  display: grid;
  gap: 0;
}

.login-card .login-form .el-form-item {
  display: block;
  margin: 0 0 16px;
}

.login-card .login-form .el-form-item__label {
  display: block !important;
  width: 100% !important;
  height: auto !important;
  margin: 0 0 6px;
  padding: 0 !important;
  text-align: left !important;
  line-height: 1.25 !important;
  color: #1c1f23;
  font-size: 13px;
  font-weight: 600;
}

.login-card .login-form .el-form-item__content {
  display: block;
  margin-left: 0 !important;
}

.login-card .login-form .el-input {
  width: 100%;
}

.login-card .el-input__wrapper {
  min-height: 40px;
  padding: 1px 12px;
  border-radius: 6px !important;
  background: #fff !important;
  box-shadow: 0 0 0 1px #e5e6e8 inset !important;
}

.login-card .el-input__wrapper:hover {
  box-shadow: 0 0 0 1px #c8c9cc inset !important;
}

.login-card .el-input__wrapper.is-focus {
  box-shadow: 0 0 0 1px #0077fa inset !important;
}

.login-card .el-input__prefix {
  color: #888d92;
  margin-right: 6px;
}

.login-card .el-input__inner {
  color: #1c1f23;
  font-size: 14px;
}

.login-captcha {
  display: grid;
  grid-template-columns: 1fr 140px;
  gap: 10px;
  align-items: stretch;
}

.login-captcha-image {
  height: 40px;
  margin: 0;
  padding: 0;
  border: 1px solid #e5e6e8;
  border-radius: 6px;
  background: #f5f6f8;
  cursor: pointer;
  overflow: hidden;
  display: grid;
  place-items: center;
  color: #6b7075;
  font-size: 12px;
}

.login-captcha-image:hover:not(:disabled) {
  border-color: #c8c9cc;
}

.login-captcha-image:disabled {
  cursor: wait;
  opacity: 0.75;
}

.login-captcha-image img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}

.login-card .el-alert {
  margin: 0 0 12px;
}

.login-card .wfull {
  width: 100%;
  height: 40px;
  margin-top: 4px;
  border-radius: 6px;
  font-size: 14px;
  font-weight: 600;
}

.login-footer {
  margin-top: 20px;
  text-align: center;
  color: #888d92;
  font-size: 12px;
}

@media (max-width: 620px) {
  .login-card {
    padding: 28px 20px 22px;
  }
  .login-card h1 {
    font-size: 22px;
  }
  .login-captcha {
    grid-template-columns: 1fr 120px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .login-card {
    animation: none;
  }
}
</style>
