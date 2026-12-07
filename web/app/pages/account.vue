<script setup lang="ts">
useHead({ title: 'Your account · Bount.ing' })

const { data: acct, error, refresh } = await useApi<Account>('/api/account', { key: 'account' })
const signedOut = computed(() => error.value?.statusCode === 401)
const busy = ref(false)
const done = ref('')
const failed = ref('')

async function run(fn: () => Promise<unknown>) {
  busy.value = true
  failed.value = ''
  try { await fn() } catch { failed.value = 'That did not go through. Please try again.' }
  busy.value = false
}

const setWork = (optin: boolean) => run(async () => {
  await post('/api/account/work', { optin })
  await refresh()
})
const signOut = () => run(async () => {
  await post('/api/auth/logout')
  await navigateTo('/')
})
const remove = () => run(async () => {
  await post('/api/account/delete')
  done.value = 'Your account is deleted: your email, your sessions and your codes are gone.'
  acct.value = undefined
})
</script>

<template>
  <section class="prose">
    <h1>Your account</h1>

    <p v-if="done" class="callout">{{ done }}</p>

    <template v-else-if="signedOut">
      <p class="lead">You are not signed in.</p>
      <NuxtLink to="/join" class="cta">Sign in</NuxtLink>
    </template>

    <template v-else-if="acct">
      <table class="kv">
        <tbody>
          <tr><th>Email</th><td>{{ acct.email }}</td></tr>
          <tr><th>Since</th><td>{{ new Date(acct.created_at).toLocaleDateString('en-GB') }}</td></tr>
        </tbody>
      </table>

      <h2>Paid work by mail</h2>
      <label class="check">
        <input type="checkbox" :checked="acct.work_optin" :disabled="busy" @change="setWork(($event.target as HTMLInputElement).checked)">
        <span>Send me paid work that matches me.
          <template v-if="acct.work_optin && acct.work_optin_at"> Ticked on {{ new Date(acct.work_optin_at).toLocaleDateString('en-GB') }}.</template>
          Unticked, we only ever mail you sign-in codes.</span>
      </label>

      <h2>Leave</h2>
      <p class="muted">Deleting the account removes your email, your sessions and your codes at once.</p>
      <div class="cta-row">
        <button type="button" class="cta danger" :disabled="busy" @click="remove">Delete my account</button>
        <button type="button" class="back" :disabled="busy" @click="signOut">Sign out</button>
      </div>
      <p v-if="failed" class="error">{{ failed }}</p>
    </template>
  </section>
</template>
