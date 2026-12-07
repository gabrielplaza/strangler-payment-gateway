<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'

interface Order {
  order_id: string
  customer_id: string
  amount_cents: number
  currency: string
  status: string
}

interface PaymentResponse {
  payment_id: string
  order_id: string
  customer_id: string
  status: 'PENDING' | 'AUTHORIZED' | 'DECLINED'
  decline_reason?: string
  amount_cents: number
  currency: string
  payment_method: string
  created_at: string
}

interface RequestLog {
  id: string
  timestamp: string
  target: 'PHP Monolith' | 'Go Payment Service'
  endpoint: string
  httpStatus: number
  replayed: boolean
  payload: unknown
}

const orders = ref<Order[]>([])
const loadingOrders = ref(false)
const submittingOrder = ref(false)
const submittingPayment = ref(false)
const logs = ref<RequestLog[]>([])
const lastPayment = ref<PaymentResponse | null>(null)

const newOrder = reactive({
  customer_id: 'cust-991',
  amount_cents: 15990,
  currency: 'BRL',
})

const paymentForm = reactive({
  order_id: 'ord-2026-0001',
  customer_id: 'cust-991',
  amount_cents: 15990,
  currency: 'BRL',
  payment_method: 'PIX',
  idempotency_key: crypto.randomUUID(),
})

function formatMoney(cents: number, currency: string): string {
  return new Intl.NumberFormat('pt-BR', {
    style: 'currency',
    currency: currency || 'BRL',
  }).format(cents / 100)
}

function addLog(entry: Omit<RequestLog, 'id' | 'timestamp'>) {
  logs.value.unshift({
    ...entry,
    id: crypto.randomUUID(),
    timestamp: new Date().toLocaleTimeString('pt-BR'),
  })
}

async function fetchOrders() {
  loadingOrders.value = true
  try {
    const res = await fetch('/api/v1/orders')
    const data = await res.json()
    orders.value = data.orders ?? []
    addLog({
      target: 'PHP Monolith',
      endpoint: 'GET /api/v1/orders',
      httpStatus: res.status,
      replayed: false,
      payload: data,
    })
  } finally {
    loadingOrders.value = false
  }
}

async function createOrder() {
  submittingOrder.value = true
  try {
    const res = await fetch('/api/v1/orders', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(newOrder),
    })
    const created: Order = await res.json()
    orders.value.unshift(created)
    selectOrderForPayment(created)
    addLog({
      target: 'PHP Monolith',
      endpoint: 'POST /api/v1/orders',
      httpStatus: res.status,
      replayed: false,
      payload: created,
    })
  } finally {
    submittingOrder.value = false
  }
}

function selectOrderForPayment(order: Order) {
  paymentForm.order_id = order.order_id
  paymentForm.customer_id = order.customer_id
  paymentForm.amount_cents = order.amount_cents
  paymentForm.currency = order.currency
  paymentForm.idempotency_key = crypto.randomUUID()
}

function regenerateIdempotencyKey() {
  paymentForm.idempotency_key = crypto.randomUUID()
}

function fillBlockedCustomer() {
  paymentForm.customer_id = 'cust-blocked'
  paymentForm.idempotency_key = crypto.randomUUID()
}

async function authorizePayment() {
  submittingPayment.value = true
  try {
    const res = await fetch('/api/v1/payments/authorize', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'Idempotency-Key': paymentForm.idempotency_key,
      },
      body: JSON.stringify({
        order_id: paymentForm.order_id,
        customer_id: paymentForm.customer_id,
        amount_cents: paymentForm.amount_cents,
        currency: paymentForm.currency,
        payment_method: paymentForm.payment_method,
      }),
    })
    const data = await res.json()
    const replayed = res.headers.get('X-Idempotency-Replayed') === 'true'
    if (res.ok) {
      lastPayment.value = data
    }
    addLog({
      target: 'Go Payment Service',
      endpoint: 'POST /api/v1/payments/authorize',
      httpStatus: res.status,
      replayed,
      payload: data,
    })
  } finally {
    submittingPayment.value = false
  }
}

onMounted(() => {
  fetchOrders()
})
</script>

<template>
  <main class="container">
    <header class="header">
      <div>
        <h1>Strangler Fig & Payment Gateway</h1>
        <p class="subtitle">
          Frontend Vue 3 + TypeScript consumindo o API Gateway Nginx (<code>:8080</code>)
        </p>
      </div>
      <div style="display: flex; gap: 0.5rem">
        <span class="badge badge-php">/api/v1/orders → PHP 8.3</span>
        <span class="badge badge-go">/api/v1/payments → Go 1.24</span>
      </div>
    </header>

    <section class="grid">
      <article class="card">
        <div class="card-title">
          <h2>1. Pedidos (Monólito Legado)</h2>
          <span class="badge badge-php">PHP 8.3</span>
        </div>

        <form @submit.prevent="createOrder">
          <div class="form-group">
            <label for="order-customer">Customer ID</label>
            <input id="order-customer" v-model="newOrder.customer_id" required />
          </div>
          <div class="row">
            <div class="form-group">
              <label for="order-amount">Valor (centavos)</label>
              <input
                id="order-amount"
                v-model.number="newOrder.amount_cents"
                type="number"
                min="1"
                required
              />
            </div>
            <div class="form-group">
              <label for="order-currency">Moeda</label>
              <input id="order-currency" v-model="newOrder.currency" maxlength="3" required />
            </div>
          </div>
          <div class="actions">
            <button type="submit" class="btn-secondary" :disabled="submittingOrder">
              {{ submittingOrder ? 'Criando...' : 'Criar Pedido no Legado' }}
            </button>
            <button type="button" class="btn-ghost" :disabled="loadingOrders" @click="fetchOrders">
              Recarregar
            </button>
          </div>
        </form>

        <div style="margin-top: 1.25rem">
          <div v-for="order in orders" :key="order.order_id" class="order-item">
            <div>
              <strong>{{ order.order_id }}</strong>
              <div style="font-size: 0.8rem; color: var(--muted)">
                {{ order.customer_id }} · {{ formatMoney(order.amount_cents, order.currency) }}
              </div>
            </div>
            <button type="button" class="btn-ghost" @click="selectOrderForPayment(order)">
              Pagar →
            </button>
          </div>
        </div>
      </article>

      <article class="card">
        <div class="card-title">
          <h2>2. Autorizar Pagamento (Novo Serviço)</h2>
          <span class="badge badge-go">Go + Outbox + Redis</span>
        </div>

        <form @submit.prevent="authorizePayment">
          <div class="row">
            <div class="form-group">
              <label for="pay-order">Order ID</label>
              <input id="pay-order" v-model="paymentForm.order_id" required />
            </div>
            <div class="form-group">
              <label for="pay-customer">Customer ID</label>
              <input id="pay-customer" v-model="paymentForm.customer_id" required />
            </div>
          </div>

          <div class="row">
            <div class="form-group">
              <label for="pay-amount">Valor (centavos)</label>
              <input
                id="pay-amount"
                v-model.number="paymentForm.amount_cents"
                type="number"
                min="1"
                required
              />
            </div>
            <div class="form-group">
              <label for="pay-method">Método</label>
              <select id="pay-method" v-model="paymentForm.payment_method">
                <option value="PIX">PIX</option>
                <option value="CREDIT_CARD">CREDIT_CARD</option>
                <option value="BOLETO">BOLETO</option>
              </select>
            </div>
          </div>

          <div class="form-group">
            <label for="pay-idem">
              Idempotency-Key
              <button
                type="button"
                class="btn-ghost"
                style="margin-left: 0.5rem"
                @click="regenerateIdempotencyKey"
              >
                Gerar nova chave
              </button>
              <button
                type="button"
                class="btn-ghost"
                style="margin-left: 0.35rem"
                @click="fillBlockedCustomer"
              >
                Simular Antifraude (Decline)
              </button>
            </label>
            <input id="pay-idem" v-model="paymentForm.idempotency_key" required />
          </div>

          <div class="actions">
            <button type="submit" class="btn-primary" :disabled="submittingPayment">
              {{ submittingPayment ? 'Processando...' : 'Autorizar / Reenviar com mesma chave' }}
            </button>
          </div>
        </form>

        <div v-if="lastPayment" style="margin-top: 1rem">
          <div style="display: flex; gap: 0.5rem; align-items: center">
            <span>Último retorno:</span>
            <span
              class="badge"
              :class="lastPayment.status === 'AUTHORIZED' ? 'badge-ok' : 'badge-danger'"
            >
              {{ lastPayment.status }}
            </span>
          </div>
          <pre>{{ JSON.stringify(lastPayment, null, 2) }}</pre>
        </div>
      </article>
    </section>

    <section class="card log-list">
      <div class="card-title">
        <h2>Tráfego no API Gateway (Strangler Fig Log)</h2>
        <span style="font-size: 0.82rem; color: var(--muted)">
          Reenvie um pagamento com a mesma <code>Idempotency-Key</code> para ver HTTP 200 + Cache Redis
        </span>
      </div>

      <div v-for="item in logs" :key="item.id" class="log-entry">
        <div class="log-meta">
          <strong>{{ item.timestamp }}</strong>
          <span
            class="badge"
            :class="item.target === 'Go Payment Service' ? 'badge-go' : 'badge-php'"
          >
            {{ item.target }}
          </span>
          <code>{{ item.endpoint }}</code>
          <span
            class="badge"
            :class="item.httpStatus < 300 ? 'badge-ok' : 'badge-danger'"
          >
            HTTP {{ item.httpStatus }}
          </span>
          <span v-if="item.replayed" class="badge badge-warn">
            X-Idempotency-Replayed: true (Redis)
          </span>
        </div>
        <pre>{{ JSON.stringify(item.payload, null, 2) }}</pre>
      </div>
    </section>
  </main>
</template>
