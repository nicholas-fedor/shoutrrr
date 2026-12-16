// Package prompt asks the user of a config generator for answers on the
// terminal.
//
// A [Dialog] asks for a string or a yes or no answer, checks it, and asks again
// until the answer is valid. A prop value given for the question answers it
// without asking. Once the input ends, the dialog stops asking, and each
// question without an answer returns why.
//
// Before the dialog starts, [KnownProps] checks a generator's props against the
// keys it reads. [KnownArgs] checks its args against how many it reads.
package prompt
