<script setup lang="ts">
// Sign-up and sign-in are the same three screens, one question each:
// email, then the code from the mail, then the work box (first time only).
useHead({ title: 'Sign in · Bount.ing' })

const step = ref(1)
const email = ref('')
const code = ref('')
const work = ref(false)
const sending = ref(false)
const error = ref('')
const codeInput = ref<HTMLInputElement | null>(null)

function message(e: any, fallback: string) {
  return e?.data?.message ?? fallback
}

async function sendCode() {
  error.value = ''
  sending.value = true
  track(2)
  try {
    await post('/api/auth/code', { email: email.value.trim() })
    step.value = 2
    code.value = ''
    track(3)
    nextTick(() => codeInput.value?.focus())
  } catch (e: any) {
    error.value = message(e, 'That did not go through. Please try again.')
  } finally {
    sending.value = false
  }
}

async function verify() {
  error.value = ''
  sending.value = true
  try {
    const res = await post<{ new: boolean, work_optin: boolean }>('/api/auth/verify',
      { email: email.value.trim(), code: code.value.trim() })
    track(4)
    if (res.work_optin) return navigateTo('/missions')
    step.value = 3
  } catch (e: any) {
    const left = e?.data?.left
    error.value = left ? `That code is not right. ${left} ${left === 1 ? 'try' : 'tries'} left.` : message(e, 'That code is not right.')
    if (e?.status === 410) { step.value = 1; error.value = message(e, 'This code has expired. Ask for a new one.') }
  } finally {
    sending.value = false
  }
}

async function finish() {
  sending.value = true
  try {
    if (work.value) await post('/api/account/work', { optin: true })
  } catch {}
  track(5)
  sending.value = false
  return navigateTo('/missions')
}
</script>

<template>
  <section class="join">
    <p class="kicker">Sign in · {{ step }} of 3</p>

    <form v-if="step === 1" class="form" @submit.prevent="sendCode">
      <h1>What is your email?</h1>
      <p class="muted">We send you a 6-digit code. No password.</p>
      <label for="email">Email</label>
      <input id="email" v-model="email" type="email" required autocomplete="email" inputmode="email">
      <p v-if="error" class="error">{{ error }}</p>
      <button type="submit" class="cta" :disabled="sending">{{ sending ? 'Sending…' : 'Send me the code' }}</button>
      <p class="note">By signing in you open a free account to see the list. <NuxtLink to="/privacy">Privacy</NuxtLink></p>
    </form>

    <form v-else-if="step === 2" class="form" @submit.prevent="verify">
      <h1>Type the code</h1>
      <p class="muted">Sent to <b>{{ email }}</b>. It expires in 10 minutes.</p>
      <label for="code">Code</label>
      <input id="code" ref="codeInput" v-model="code" class="code" type="text" required inputmode="numeric"
        autocomplete="one-time-code" pattern="[0-9]{6}" maxlength="6">
      <p v-if="error" class="error">{{ error }}</p>
      <button type="submit" class="cta" :disabled="sending || code.length !== 6">{{ sending ? 'Checking…' : 'Sign in' }}</button>
      <button type="button" class="back" @click="step = 1; error = ''">← Other email, or send a new code</button>
    </form>

    <form v-else class="form" @submit.prevent="finish">
      <h1>You're in.</h1>
      <p class="muted">One last question, and you can change the answer any time in your account.</p>
      <label class="check">
        <input v-model="work" type="checkbox">
        <span>Send me paid work that matches me. Only you decide: without this box ticked, we only
          ever mail you sign-in codes.</span>
      </label>
      <button type="submit" class="cta" :disabled="sending">See the missions</button>
    </form>
  </section>
</template>
