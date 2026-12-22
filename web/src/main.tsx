import { ProviderSetup } from './providerSetup'
import {Creators} from './creators'
import {SellerCases} from './cases'
import {AdminDesk,MerchantDesk} from './desks'
import {WatchPage} from './watch'
import {SupportPage, SellerPage, PaymentsPage} from './operations'
import {AccountPage, RecoveryPage} from './security'
import '@fontsource-variable/inter'
import '@fontsource/barlow-condensed/latin-800-italic.css'
import './styles.css'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter, Link, Route, Routes } from 'react-router-dom'
import { Empty, Layout } from './components'
import { Home, StorePage } from './discovery'
import { ProductPage } from './product'
import { CartPage, CheckoutPage, OrderPage, OrdersPage, SignInPage } from './purchase'
import { HelpPage, SupportChat } from './help'
import { StoreProvider } from './state'

createRoot(document.getElementById('root')!).render(
  <StrictMode><BrowserRouter><StoreProvider>
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<Home />} />
        <Route path="store" element={<StorePage />} />
        <Route path="game/:slug" element={<ProductPage />} />
        <Route path="creators" element={<Creators />} />
        <Route path="creator/:handle" element={<Creators />} />
        <Route path="seller-cases" element={<SellerCases />} />
        <Route path="insights" element={<AdminDesk />} />
        <Route path="merchant" element={<MerchantDesk />} />
        <Route path="wishlist" element={<WatchPage />} />
        <Route path="cart" element={<CartPage />} />
        <Route path="checkout" element={<CheckoutPage />} />
        <Route path="signin" element={<SignInPage />} />
        <Route path="setup" element={<ProviderSetup />} />
        <Route path="register" element={<SignInPage />} />
        <Route path="orders" element={<OrdersPage />} />
        <Route path="orders/:id" element={<OrderPage />} />
        <Route path="payments" element={<PaymentsPage />} />
        <Route path="sell" element={<SellerPage />} />
        <Route path="support" element={<SupportPage />} />
        <Route path="account" element={<AccountPage />} />
        <Route path="recover" element={<RecoveryPage />} />
        <Route path="help" element={<HelpPage />} />
        <Route path="faq" element={<HelpPage />} />
        <Route path="*" element={<div className="wrap page"><Empty title="Page not found" text="This page may have moved."
          action={<Link className="button primary" to="/">Back to Checkpoint</Link>} /></div>} />
      </Route>
    </Routes>
    <SupportChat />
  </StoreProvider></BrowserRouter></StrictMode>,
)
