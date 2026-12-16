// Package runtime holds the RuntimeAdapter and SessionReader interfaces and
// the desired-state types the generator core (runtime/generator, C6; docs/04
// §3.6, §4.2.8) hands to the adapter. kagent is the only runtime (docs/00
// §32); its implementation is runtime/kagent. The interfaces are the seam the
// console core is tested through with fakes, so this package imports no
// kagent types.
package runtime
