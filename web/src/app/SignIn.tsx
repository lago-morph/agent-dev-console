import { loginHref } from './session.ts'
import { ThemeSwitch } from './ThemeSwitch.tsx'

/** Screen shown before sign-in (the dark-mode switch is here too, UI-54). */
export function SignIn() {
  return (
    <>
      <div className="signin-top">
        <ThemeSwitch />
      </div>
      <section className="card signin">
        <h1>Agent Developer Console</h1>
        <p>
          Configure Workers, Prompts, Models, Connections, Endpoints, GitRepositories and Credentials. Sign in to use
          the console.
        </p>
        <a className="button primary" href={loginHref()}>
          Sign in
        </a>
      </section>
    </>
  )
}
