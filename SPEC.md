# Implementation Spec

This is to be a direct port of stembot-rust v3.1.0

# Requirements
1. Replicate the general project structure used for stembot-rust.
2. When porting unit tests, ensure the expected values are represenent as simple data types: strings, integers, etc.
3. Use the unit tests as data contracts to enforce protocol compatiblity.
4. Use godantic to model, decode, and serialize data structures. Don't use class inheritance used in stembot.

# References
1. stembot-rust
    ../stembot-rust
    https://github.com/phnomcobra/stembot-rust/releases/tag/v3.1.0
2. stembod-python (reference design)
    ../stembot-python
    https://github.com/phnomcobra/stembot-python/releases/tag/v3.1.0
