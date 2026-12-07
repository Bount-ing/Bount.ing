<script setup lang="ts">
useHead({ title: 'Privacy · Bount.ing' })
const c = useRuntimeConfig().public
</script>

<template>
  <article class="prose">
    <h1>Privacy</h1>

    <h2>Who is responsible</h2>
    <table class="kv">
      <tbody>
        <tr><th>Controller</th><td>{{ c.controllerName }}</td></tr>
        <tr v-if="c.controllerTaxId"><th>Tax ID</th><td>{{ c.controllerTaxId }}</td></tr>
        <tr><th>Contact</th><td>{{ c.contactEmail }}</td></tr>
      </tbody>
    </table>

    <h2>Your account</h2>
    <p>To show you the mission list we keep your email address, the date your account was opened and
      the last time you signed in. Sign-in codes are kept as a one-way hash for about a day, and your
      session as a hash of its token for 90 days. The basis is the service you asked for (GDPR
      art. 6.1.b): without an account there is no list to show.</p>

    <h2>Paid work by mail</h2>
    <p>Only if you tick "Send me paid work that matches me" do we write to you about work, and we keep
      the date you ticked it. The basis is your consent (GDPR art. 6.1.a). You can untick it at any time
      in <NuxtLink to="/account">your account</NuxtLink>; from then on we mail you nothing but sign-in codes.</p>

    <h2>Visits</h2>
    <p>The pages count how far each visit gets (landing, email, code, signed in, last question). Each visit
      has a random identifier kept in your browser for that tab only. We store that identifier, the furthest
      step and the campaign tag of the link you followed, if any. We don't store your IP address or your
      email with a visit. The only cookie is the session cookie, set when you sign in. No analytics
      service, no third-party scripts, no external fonts.</p>

    <h2>Your rights</h2>
    <p>You can delete your account in one click in <NuxtLink to="/account">your account</NuxtLink>. You can
      also ask to see or correct what we hold by writing to the contact above, and complain to your data
      protection authority (in Spain, the AEPD).</p>

    <h2>Where the data is</h2>
    <p>On a server we rent from IONOS SE in Germany (the hosting provider, acting on our behalf). Sign-in
      codes are sent through Resend. Nothing is sold or shared.</p>

    <h2>Program data</h2>
    <p>The missions come from public bug bounty programs, through
      <a href="https://github.com/arkadiyt/bounty-targets-data" rel="noopener">bounty-targets-data</a>
      (MIT licence, copyright (c) 2017 Arkadiy Tetelman). We keep a program's name, link, reward range, number of targets and kinds of
      asset; its rules and scope stay on the platform. A platform that wants its programs removed can write
      to the contact above.</p>
  </article>
</template>
